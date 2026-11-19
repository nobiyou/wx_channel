#include "runtime.h"
#include <bcrypt.h>
#include <tlhelp32.h>
#include <cstring>

namespace liteapp {
uintptr_t base = 0;
std::atomic<uint64_t> read_failures{0};
const Entry entries[8] = {
    {0x2869ca0, "4157415641554154565755534881ec380300000f29b42420"},
    {0x5b2c560, "41565657534881ecb80100004889d64889cf833d97152508"},
    {0x2864a20, "415741564154565755534881eca00200000f29b424900200"},
    {0x2ada380, "56574883ec384c89ce4889d7488b052dce130b4831e04889"},
    {0x58076b0, "40534883ec20488bd9eb0f488bcbe8ed7a010085c0741348"},
    {0x5b010f0, "56574883ec58488b05c36011084831e04889442450c64424"},
    {0x5a8be70, "4885c9740aba28000000e991c937fec356574883ec284885"},
    {0x3e0c2d0, "89d0c3cccccccccccccccccccccccccc803d5d62f709010f"}
};
bool read_memory(uintptr_t address, void* output, size_t bytes) {
    if (!address || bytes > (8u << 20) || address + bytes < address) return false;
    SIZE_T copied = 0;
    return ReadProcessMemory(GetCurrentProcess(), reinterpret_cast<void*>(address), output, bytes, &copied) && copied == bytes;
}
std::string string_at(uintptr_t address, size_t limit) {
    unsigned char value[24];
    if (!read_memory(address, value, sizeof(value))) return {};
    int marker = static_cast<signed char>(value[23]);
    uint64_t length = marker;
    uintptr_t data = address;
    if (marker < 0) { std::memcpy(&data, value, 8); std::memcpy(&length, value+8, 8); }
    if (length > limit) return {};
    std::string text(static_cast<size_t>(length), '\0');
    if (length && !read_memory(data, &text[0], text.size())) return {};
    return text;
}
uintptr_t field(uintptr_t address, const std::string& key) {
    unsigned char value[32];
    if (!read_memory(address, value, sizeof(value)) || value[24] != 6) return 0;
    uintptr_t start, end; std::memcpy(&start,value,8); std::memcpy(&end,value+8,8);
    if (end < start || end-start > 8192 || (end-start)%32) return 0;
    for (auto at = start; at < end; at += 32) if (string_at(at,160) == key) return read<uintptr_t>(at+24);
    return 0;
}
std::string variant_string(uintptr_t address, size_t limit) {
    return address && read<unsigned char>(address+24) == 4 ? string_at(address,limit) : std::string{};
}
bool verify_runtime() {
    auto module = GetModuleHandleW(L"flue.dll");
    if (!module) return false;
    wchar_t path[4096];
    if (!GetModuleFileNameW(module,path,4096)) return false;
    auto file = CreateFileW(path,GENERIC_READ,FILE_SHARE_READ|FILE_SHARE_DELETE,nullptr,OPEN_EXISTING,FILE_ATTRIBUTE_NORMAL,nullptr);
    if (file == INVALID_HANDLE_VALUE) return false;
    BCRYPT_ALG_HANDLE algorithm = nullptr; BCRYPT_HASH_HANDLE hash = nullptr;
    bool ok = BCryptOpenAlgorithmProvider(&algorithm,BCRYPT_SHA256_ALGORITHM,nullptr,0) >= 0 &&
        BCryptCreateHash(algorithm,&hash,nullptr,0,nullptr,0,0) >= 0;
    std::vector<unsigned char> buffer(64*1024); DWORD count = 0;
    while (ok) {
        if (!ReadFile(file,buffer.data(),static_cast<DWORD>(buffer.size()),&count,nullptr)) { ok=false; break; }
        if (!count) break;
        ok = BCryptHashData(hash,buffer.data(),count,0) >= 0;
    }
    unsigned char digest[32];
    ok = ok && BCryptFinishHash(hash,digest,sizeof(digest),0) >= 0;
    if (hash) BCryptDestroyHash(hash);
    if (algorithm) BCryptCloseAlgorithmProvider(algorithm,0);
    CloseHandle(file);
    const char* hex = "0123456789abcdef"; std::string actual;
    if (ok) for (auto byte : digest) { actual += hex[byte>>4]; actual += hex[byte&15]; }
    if (actual != "852ace3fc1d2d865ac99f3b87bf83c28595a5076577ce498801a9eab2b74fe48") return false;
    base = reinterpret_cast<uintptr_t>(module);
    for (auto entry : entries) {
        unsigned char bytes[24]; MEMORY_BASIC_INFORMATION range{};
        if (!VirtualQuery(reinterpret_cast<void*>(base+entry.offset),&range,sizeof(range)) || !(range.Protect & (PAGE_EXECUTE|PAGE_EXECUTE_READ|PAGE_EXECUTE_READWRITE|PAGE_EXECUTE_WRITECOPY)) || !read_memory(base+entry.offset,bytes,24)) return false;
        for (unsigned i=0;i<24;++i) if (bytes[i] != ((std::strchr(hex,entry.signature[i*2])-hex)*16+(std::strchr(hex,entry.signature[i*2+1])-hex))) return false;
    }
    return true;
}
bool valid_page(uintptr_t page) {
    return page && read<uintptr_t>(page) == base+0xbdcecb0 &&
        read<uintptr_t>(read<uintptr_t>(page+0x18)) == base+0xbec18b8 && read<uintptr_t>(page+0x88);
}
DWORD browser_thread() {
    using Description = HRESULT(WINAPI*)(HANDLE,PWSTR*);
    auto function=GetProcAddress(GetModuleHandleW(L"kernel32.dll"),"GetThreadDescription");
    Description describe=nullptr;
    static_assert(sizeof(describe)==sizeof(function),"function pointer ABI changed");
    std::memcpy(&describe,&function,sizeof(describe));
    if (!describe) return 0;
    auto snapshot = CreateToolhelp32Snapshot(TH32CS_SNAPTHREAD,0);
    if (snapshot == INVALID_HANDLE_VALUE) return 0;
    THREADENTRY32 entry{}; entry.dwSize=sizeof(entry); DWORD found=0;
    if (Thread32First(snapshot,&entry)) do {
        if (entry.th32OwnerProcessID != GetCurrentProcessId()) continue;
        auto thread=OpenThread(THREAD_QUERY_LIMITED_INFORMATION,FALSE,entry.th32ThreadID);
        if (!thread) continue;
        PWSTR name=nullptr;
        if (describe(thread,&name) >= 0 && name && std::wcscmp(name,L"CrBrowserMain")==0) found=entry.th32ThreadID;
        if (name) LocalFree(name);
        CloseHandle(thread);
        if (found) break;
    } while (Thread32Next(snapshot,&entry));
    CloseHandle(snapshot); return found;
}
}
