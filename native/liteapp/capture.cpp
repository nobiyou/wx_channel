#include "runtime.h"
#include "../third_party/minhook/include/MinHook.h"
#include <tlhelp32.h>

extern "C" {
void* wx_original_0 = nullptr; void* wx_original_1 = nullptr;
void* wx_original_2 = nullptr; void* wx_original_3 = nullptr;
void wx_hook_0(); void wx_hook_1(); void wx_hook_2(); void wx_hook_3();
}
namespace liteapp {
std::atomic<bool> stopping{false}, overflow{false};
std::atomic<unsigned> active_hooks{0};
std::atomic<DWORD> main_thread{0};
std::string callback_prefix;
static std::mutex requests_mutex;
static std::map<uintptr_t, uint64_t> requests;
using PeekMessage = BOOL(WINAPI*)(LPMSG,HWND,UINT,UINT,UINT);
static PeekMessage original_peek = nullptr;

void observe(HookFrame* args, unsigned kind) {
    if (kind == 0) {
        if (string_at(args->r8,160) != "H5ExtTransfer" || variant_string(field(args->r9,"scope"),160) != "pc_finder_liteapp") return;
        auto path=variant_string(field(args->r9,"url"),512);
        if (path.rfind("/cgi/",0) != 0 && path.rfind("/cgi-bin/",0) != 0) return;
        auto callback=read<uintptr_t>(read<uintptr_t>(args->rsp+40));
        if (!callback) return;
        std::lock_guard<std::mutex> lock(requests_mutex);
        if (requests.size()<1024) requests[callback]=GetTickCount64();
    } else if (kind == 1) {
        auto callback=read<uintptr_t>(args->rcx);
        {
            std::lock_guard<std::mutex> lock(requests_mutex);
            auto found=requests.find(callback);
            if (found==requests.end()) return;
            auto at=found->second; requests.erase(found);
            if (GetTickCount64()-at>120000) return;
        }
        auto raw=variant_string(field(field(field(args->rdx,"__params"),"jsapi_resp"),"resp_json"),2<<20);
        if (!raw.empty()) emit("{\"kind\":\"api\",\"raw\":"+quote(raw)+"}");
    } else if (kind == 2) {
        auto raw=variant_string(args->rdx,8<<20);
        if (raw.rfind(callback_prefix,0)==0) emit("{\"kind\":\"page_result\",\"raw\":"+quote(raw)+"}");
    } else if (!main_thread && thread_check_addr && read<uintptr_t>(args->rcx-0x50)==base+thread_check_addr) {
        auto thread=browser_thread();
        if (thread==GetCurrentThreadId()) main_thread=thread;
    }
}
void expire_requests() {
    std::lock_guard<std::mutex> lock(requests_mutex);
    auto now=GetTickCount64();
    for (auto it=requests.begin();it!=requests.end();) {
        if (now-it->second>120000) it=requests.erase(it); else ++it;
    }
}
static BOOL WINAPI hooked_peek(LPMSG message,HWND window,UINT first,UINT last,UINT remove) {
    HookLease lease;
    auto result=original_peek(message,window,first,last,remove);
    if (!stopping && GetCurrentThreadId()==main_thread) {
        try { pump(); } catch (...) { ++read_failures; }
    }
    return result;
}
bool install_hooks() {
    if (MH_Initialize()!=MH_OK) return false;
    void* targets[]={
        entries[0].offset ? reinterpret_cast<void*>(base+entries[0].offset) : nullptr,
        entries[1].offset ? reinterpret_cast<void*>(base+entries[1].offset) : nullptr,
        entries[5].offset ? reinterpret_cast<void*>(base+entries[5].offset) : nullptr,
        entries[2].offset ? reinterpret_cast<void*>(base+entries[2].offset) : nullptr
    };
    void* detours[]={reinterpret_cast<void*>(&wx_hook_0),reinterpret_cast<void*>(&wx_hook_1),reinterpret_cast<void*>(&wx_hook_2),reinterpret_cast<void*>(&wx_hook_3)};
    void** originals[]={&wx_original_0,&wx_original_1,&wx_original_2,&wx_original_3};
    if (!targets[0] || !targets[1]) { MH_Uninitialize(); return false; }
    for (unsigned i=0;i<4;++i) {
        if (!targets[i]) continue;
        if (MH_CreateHook(targets[i],detours[i],originals[i])!=MH_OK) { MH_Uninitialize(); return false; }
    }
    auto peek=GetProcAddress(GetModuleHandleW(L"user32.dll"),"PeekMessageW");
    if (!peek || MH_CreateHook(reinterpret_cast<void*>(peek),reinterpret_cast<void*>(&hooked_peek),reinterpret_cast<void**>(&original_peek))!=MH_OK || MH_EnableHook(MH_ALL_HOOKS)!=MH_OK) {
        MH_Uninitialize(); return false;
    }
    main_thread=browser_thread(); return true;
}
static bool threads_outside_module() {
    HMODULE module=nullptr;
    if (!GetModuleHandleExW(GET_MODULE_HANDLE_EX_FLAG_FROM_ADDRESS|GET_MODULE_HANDLE_EX_FLAG_UNCHANGED_REFCOUNT,reinterpret_cast<LPCWSTR>(&threads_outside_module),&module)) return false;
    auto begin=reinterpret_cast<uintptr_t>(module);
    auto dos=reinterpret_cast<IMAGE_DOS_HEADER*>(begin);
    auto end=begin+reinterpret_cast<IMAGE_NT_HEADERS64*>(begin+dos->e_lfanew)->OptionalHeader.SizeOfImage;
    auto snapshot=CreateToolhelp32Snapshot(TH32CS_SNAPTHREAD,0);
    if (snapshot==INVALID_HANDLE_VALUE) return false;
    THREADENTRY32 entry{}; entry.dwSize=sizeof(entry); bool safe=true;
    if (Thread32First(snapshot,&entry)) do {
        if (entry.th32OwnerProcessID!=GetCurrentProcessId() || entry.th32ThreadID==GetCurrentThreadId()) continue;
        auto thread=OpenThread(THREAD_SUSPEND_RESUME|THREAD_GET_CONTEXT|THREAD_QUERY_LIMITED_INFORMATION,FALSE,entry.th32ThreadID);
        if (!thread) { safe=false; break; }
        CONTEXT context{}; context.ContextFlags=CONTEXT_CONTROL;
        if (SuspendThread(thread)==static_cast<DWORD>(-1)) safe=false;
        else {
            if (!GetThreadContext(thread,&context) || (context.Rip>=begin && context.Rip<end)) safe=false;
            ResumeThread(thread);
        }
        CloseHandle(thread);
        if (!safe) break;
    } while (Thread32Next(snapshot,&entry));
    CloseHandle(snapshot); return safe;
}
bool remove_hooks() {
    stopping=true;
    if (MH_DisableHook(MH_ALL_HOOKS)!=MH_OK) return false;
    auto deadline=GetTickCount64()+5000;
    while (GetTickCount64()<deadline) {
        if (!active_hooks && threads_outside_module()) {
            clear_executions();
            return MH_Uninitialize()==MH_OK;
        }
        Sleep(10);
    }
    // Keep the module mapped if quiescence cannot be proved. Never unload code
    // that another browser thread could still return into.
    return false;
}
}
extern "C" void wx_on_hook(liteapp::HookFrame* frame,unsigned kind) {
    liteapp::HookLease lease;
    if (liteapp::stopping) return;
    try { liteapp::observe(frame,kind); } catch (...) { ++liteapp::read_failures; }
}
