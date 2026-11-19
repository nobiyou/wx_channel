#include "runtime.h"
#include <algorithm>
#include <cstring>

namespace liteapp {
static std::mutex events_mutex;
static std::deque<std::string> events;
static size_t queued_bytes=0;
std::string quote(const std::string& text) {
    static const char* hex="0123456789abcdef";
    std::string result="\"";
    for (unsigned char byte:text) {
        if (byte=='"' || byte=='\\') { result+='\\'; result+=static_cast<char>(byte); }
        else if (byte<32) { result+="\\u00"; result+=hex[byte>>4]; result+=hex[byte&15]; }
        else result+=static_cast<char>(byte);
    }
    return result+'"';
}
void emit(std::string event) {
    event+='\n';
    std::lock_guard<std::mutex> lock(events_mutex);
    if (events.size()>=64 || queued_bytes+event.size()>(16u<<20)) { overflow=true; return; }
    queued_bytes+=event.size(); events.push_back(std::move(event));
}
bool flush_events(HANDLE pipe) {
    for (unsigned count=0;count<8;++count) {
        std::string event;
        {
            std::lock_guard<std::mutex> lock(events_mutex);
            if (events.empty()) return true;
            event=std::move(events.front()); events.pop_front(); queued_bytes-=event.size();
        }
        size_t offset=0;
        while (offset<event.size()) {
            DWORD written=0;
            if (!WriteFile(pipe,event.data()+offset,static_cast<DWORD>(event.size()-offset),&written,nullptr) || !written) return false;
            offset+=written;
        }
    }
    return true;
}
static DWORD run(const StartConfig& config) {
    HANDLE pipe=INVALID_HANDLE_VALUE;
    auto deadline=GetTickCount64()+5000;
    do {
        pipe=CreateFileW(config.pipe,GENERIC_READ|GENERIC_WRITE,0,nullptr,OPEN_EXISTING,0,nullptr);
        if (pipe!=INVALID_HANDLE_VALUE) break;
        Sleep(25);
    } while (GetTickCount64()<deadline);
    if (pipe==INVALID_HANDLE_VALUE) return safe_start_failure;
    ULONG server_pid=0;
    if (!GetNamedPipeServerProcessId(pipe,&server_pid) || server_pid!=config.parent_pid) { CloseHandle(pipe); return safe_start_failure; }
    auto parent=OpenProcess(SYNCHRONIZE,FALSE,config.parent_pid);
    if (!parent) { CloseHandle(pipe); return safe_start_failure; }
    if (!verify_runtime()) {
        emit("{\"kind\":\"unsupported_runtime\",\"pid\":"+std::to_string(GetCurrentProcessId())+"}");
        flush_events(pipe); CloseHandle(parent); CloseHandle(pipe); return 0;
    }
    callback_prefix="{\"wxChannelPage\":\""+std::string(config.token)+"\"";
    if (!install_hooks()) {
        emit("{\"kind\":\"attach_failed\",\"pid\":"+std::to_string(GetCurrentProcessId())+"}");
        flush_events(pipe); CloseHandle(parent); CloseHandle(pipe); return ERROR_BUSY;
    }
    emit("{\"kind\":\"ready\",\"pid\":"+std::to_string(GetCurrentProcessId())+"}");
    uint64_t last_scan=0,last_health=0; unsigned scans=0;
    std::vector<unsigned char> input; bool connected=true;
    while (connected && !stopping && !overflow && WaitForSingleObject(parent,0)==WAIT_TIMEOUT) {
        auto now=GetTickCount64();
        if (now-last_scan >= (scans<16 ? 1000u : 15000u)) { scan_pages(); last_scan=now; ++scans; }
        if (now-last_health>=5000) {
            expire_requests();
            emit("{\"kind\":\"health\",\"read_failures\":"+std::to_string(read_failures.load())+"}");
            last_health=now;
        }
        if (!flush_events(pipe)) break;
        DWORD available=0;
        if (!PeekNamedPipe(pipe,nullptr,0,nullptr,&available,nullptr)) break;
        if (available) {
            unsigned char chunk[16384]; DWORD copied=0;
            if (!ReadFile(pipe,chunk,std::min<DWORD>(available,sizeof(chunk)),&copied,nullptr) || !copied) break;
            input.insert(input.end(),chunk,chunk+copied);
            while (input.size()>=sizeof(CommandHeader)) {
                CommandHeader header; std::memcpy(&header,input.data(),sizeof(header));
                if (header.bytes>max_command_bytes || (header.bytes%2) || header.kind<1 || header.kind>3 || (header.kind!=1 && header.bytes)) { connected=false; break; }
                if (input.size()<sizeof(header)+header.bytes) break;
                if (header.kind==1) {
                    std::wstring code(header.bytes/2,L'\0');
                    if (header.bytes) std::memcpy(&code[0],input.data()+sizeof(header),header.bytes);
                    queue_execution(header,code);
                } else if (header.kind==2) stopping=true;
                else release_execution(header.call);
                input.erase(input.begin(),input.begin()+sizeof(header)+header.bytes);
            }
        } else Sleep(10);
    }
    if (overflow) emit("{\"kind\":\"capture_overflow\"}");
    bool safe=remove_hooks();
    emit(safe ? "{\"kind\":\"stopped\"}" : "{\"kind\":\"unload_deferred\"}");
    flush_events(pipe); CloseHandle(parent); CloseHandle(pipe);
    return safe ? 0 : ERROR_BUSY;
}
}
extern "C" __declspec(dllexport) DWORD WINAPI WxLiteAppStart(void* argument) {
    static std::atomic<bool> started{false};
    if (started.exchange(true)) return ERROR_ALREADY_EXISTS;
    liteapp::StartConfig config{};
    if (!liteapp::read_memory(reinterpret_cast<uintptr_t>(argument),&config,sizeof(config)) || config.version!=liteapp::protocol_version || !config.parent_pid || config.pipe[255] || config.token[63]) return liteapp::safe_start_failure;
    std::wstring pipe(config.pipe); std::string token(config.token);
    if (pipe.rfind(L"\\\\.\\pipe\\wx-channel-liteapp-",0)!=0 || token.empty() || token.find_first_not_of("0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ-_")!=std::string::npos) return liteapp::safe_start_failure;
    try { return liteapp::run(config); } catch (...) {
        // Conservatively retain the DLL if an unexpected failure interrupts
        // shutdown; the host only unloads after a successful worker exit.
        liteapp::stopping=true;
        return ERROR_GEN_FAILURE;
    }
}
BOOL WINAPI DllMain(HINSTANCE instance,DWORD reason,LPVOID) {
    // /MT's CRT and native TLS require thread attach/detach notifications.
    (void)instance; (void)reason;
    return TRUE;
}
