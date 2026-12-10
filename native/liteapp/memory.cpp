#include "runtime.h"
#include <bcrypt.h>
#include <tlhelp32.h>
#include <cstring>

namespace liteapp {
uintptr_t base = 0;
std::atomic<uint64_t> read_failures{0};
Entry entries[8] = {
    {0x2869ca0, "4157415641554154565755534881ec380300000f29b42420"},
    {0x5b2c560, "41565657534881ecb80100004889d64889cf833d97152508"},
    {0x2864a20, "415741564154565755534881eca00200000f29b424900200"},
    {0x2ada380, "56574883ec384c89ce4889d7488b052dce130b4831e04889"},
    {0x58076b0, "40534883ec20488bd9eb0f488bcbe8ed7a010085c0741348"},
    {0x5b010f0, "56574883ec58488b05c36011084831e04889442450c64424"},
    {0x5a8be70, "4885c9740aba28000000e991c937fec356574883ec284885"},
    {0x3e0c2d0, "89d0c3cccccccccccccccccccccccccc803d5d62f709010f"}
};
uintptr_t vtable_page = 0xbdcecb0;
uintptr_t vtable_page_sub = 0xbec18b8;
uintptr_t thread_check_addr = 0xbf53270;
uintptr_t scan_owner_addr = 0xdc81488;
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
static bool resolve_dynamic_hooks(uintptr_t module_base) {
    auto dos = reinterpret_cast<IMAGE_DOS_HEADER*>(module_base);
    if (dos->e_magic != IMAGE_DOS_SIGNATURE) return false;
    auto nt = reinterpret_cast<IMAGE_NT_HEADERS64*>(module_base + dos->e_lfanew);
    if (nt->Signature != IMAGE_NT_SIGNATURE) return false;

    auto section = IMAGE_FIRST_SECTION(nt);
    uintptr_t text_va = 0, text_size = 0;
    uintptr_t rdata_va = 0, rdata_size = 0;
    for (WORD i = 0; i < nt->FileHeader.NumberOfSections; ++i, ++section) {
        char name[9]{};
        std::memcpy(name, section->Name, 8);
        if (std::strcmp(name, ".text") == 0) {
            text_va = module_base + section->VirtualAddress;
            text_size = section->Misc.VirtualSize;
        } else if (std::strcmp(name, ".rdata") == 0) {
            rdata_va = module_base + section->VirtualAddress;
            rdata_size = section->Misc.VirtualSize;
        }
    }
    if (!text_va || !rdata_va) return false;

    // 1. Search for "InvokeHandlerWithCallback" in .rdata
    const char target_str[] = "InvokeHandlerWithCallback";
    const size_t target_len = sizeof(target_str) - 1;
    uintptr_t str_addr = 0;
    for (uintptr_t p = rdata_va; p + target_len <= rdata_va + rdata_size; ++p) {
        if (std::memcmp(reinterpret_cast<void*>(p), target_str, target_len) == 0) {
            str_addr = p;
            break;
        }
    }
    if (!str_addr) return false;

    // 2. Search for RIP-relative lea targeting str_addr in .text
    uintptr_t xref_addr = 0;
    for (uintptr_t p = text_va; p + 7 <= text_va + text_size; ++p) {
        auto b = reinterpret_cast<const unsigned char*>(p);
        if (b[0] == 0x48 && b[1] == 0x8d && ((b[2] & 0xc7) == 0x05)) {
            int32_t disp = *reinterpret_cast<const int32_t*>(p + 3);
            if (p + 7 + disp == str_addr) {
                xref_addr = p;
                break;
            }
        }
    }
    if (!xref_addr) return false;

    // 3. Scan backward from xref_addr to find function prologue (push r15; push r14...)
    uintptr_t fn0_addr = 0;
    for (uintptr_t p = xref_addr; p >= xref_addr - 4096 && p >= text_va; --p) {
        auto b = reinterpret_cast<const unsigned char*>(p);
        if (b[0] == 0x41 && b[1] == 0x57 && b[2] == 0x41 && b[3] == 0x56 &&
            b[4] == 0x41 && b[5] == 0x55 && b[6] == 0x41 && b[7] == 0x54) {
            fn0_addr = p;
            break;
        }
    }
    if (!fn0_addr) return false;

    // 4. Scan forward from fn0_addr within 4096 bytes for callback handler in .text
    uintptr_t fn1_addr = 0;
    for (uintptr_t p = fn0_addr; p + 7 <= fn0_addr + 4096 && p + 7 <= text_va + text_size; ++p) {
        auto b = reinterpret_cast<const unsigned char*>(p);
        if (b[0] == 0x48 && b[1] == 0x8d && ((b[2] & 0xc7) == 0x05)) {
            int32_t disp = *reinterpret_cast<const int32_t*>(p + 3);
            uintptr_t target = p + 7 + disp;
            if (target >= text_va && target + 8 <= text_va + text_size) {
                auto tb = reinterpret_cast<const unsigned char*>(target);
                if (tb[0] == 0x41 && tb[1] == 0x56 && tb[2] == 0x56 && tb[3] == 0x57 &&
                    tb[4] == 0x53 && tb[5] == 0x48 && tb[6] == 0x81 && tb[7] == 0xec) {
                    fn1_addr = target;
                    break;
                }
            }
        }
    }
    if (!fn1_addr) return false;

    entries[0].offset = fn0_addr - module_base;
    entries[1].offset = fn1_addr - module_base;
    entries[2].offset = 0;
    entries[3].offset = 0;
    entries[4].offset = 0;
    entries[5].offset = 0;
    entries[6].offset = 0;
    entries[7].offset = 0;
    vtable_page = 0;
    vtable_page_sub = 0;
    scan_owner_addr = 0;
    thread_check_addr = 0;
    return true;
}

bool verify_runtime() {
    auto module = GetModuleHandleW(L"flue.dll");
    if (!module) return false;
    base = reinterpret_cast<uintptr_t>(module);

    wchar_t path[4096];
    std::string actual;
    if (GetModuleFileNameW(module, path, 4096)) {
        auto file = CreateFileW(path, GENERIC_READ, FILE_SHARE_READ | FILE_SHARE_DELETE, nullptr, OPEN_EXISTING, FILE_ATTRIBUTE_NORMAL, nullptr);
        if (file != INVALID_HANDLE_VALUE) {
            BCRYPT_ALG_HANDLE algorithm = nullptr; BCRYPT_HASH_HANDLE hash = nullptr;
            bool ok = BCryptOpenAlgorithmProvider(&algorithm, BCRYPT_SHA256_ALGORITHM, nullptr, 0) >= 0 &&
                BCryptCreateHash(algorithm, &hash, nullptr, 0, nullptr, 0, 0) >= 0;
            std::vector<unsigned char> buffer(64 * 1024); DWORD count = 0;
            while (ok) {
                if (!ReadFile(file, buffer.data(), static_cast<DWORD>(buffer.size()), &count, nullptr)) { ok = false; break; }
                if (!count) break;
                ok = BCryptHashData(hash, buffer.data(), count, 0) >= 0;
            }
            unsigned char digest[32];
            ok = ok && BCryptFinishHash(hash, digest, sizeof(digest), 0) >= 0;
            if (hash) BCryptDestroyHash(hash);
            if (algorithm) BCryptCloseAlgorithmProvider(algorithm, 0);
            CloseHandle(file);
            const char* hex = "0123456789abcdef";
            if (ok) for (auto byte : digest) { actual += hex[byte >> 4]; actual += hex[byte & 15]; }
        }
    }

    // Profile 1: RadiumWMPF 26134
    if (actual == "852ace3fc1d2d865ac99f3b87bf83c28595a5076577ce498801a9eab2b74fe48") {
        entries[0].offset = 0x2869ca0;
        entries[1].offset = 0x5b2c560;
        entries[2].offset = 0x2864a20;
        entries[3].offset = 0x2ada380;
        entries[4].offset = 0x58076b0;
        entries[5].offset = 0x5b010f0;
        entries[6].offset = 0x5a8be70;
        entries[7].offset = 0x3e0c2d0;
        vtable_page = 0xbdcecb0;
        vtable_page_sub = 0xbec18b8;
        thread_check_addr = 0xbf53270;
        scan_owner_addr = 0xdc81488;
        const char* hex = "0123456789abcdef";
        for (auto entry : entries) {
            unsigned char bytes[24]; MEMORY_BASIC_INFORMATION range{};
            if (!VirtualQuery(reinterpret_cast<void*>(base + entry.offset), &range, sizeof(range)) || !(range.Protect & (PAGE_EXECUTE | PAGE_EXECUTE_READ | PAGE_EXECUTE_READWRITE | PAGE_EXECUTE_WRITECOPY)) || !read_memory(base + entry.offset, bytes, 24)) return false;
            for (unsigned i = 0; i < 24; ++i) if (bytes[i] != ((std::strchr(hex, entry.signature[i * 2]) - hex) * 16 + (std::strchr(hex, entry.signature[i * 2 + 1]) - hex))) return false;
        }
        return true;
    }

    // Profile 2: RadiumWMPF 13639
    if (actual == "0813124380e1c37f22adf55ec27f5ed580e0144409c41c7342f7d843f4be9328") {
        entries[0].offset = 0x37ede0;
        entries[1].offset = 0x37f690;
        entries[2].offset = 0;
        entries[3].offset = 0;
        entries[4].offset = 0;
        entries[5].offset = 0;
        entries[6].offset = 0;
        entries[7].offset = 0;
        vtable_page = 0;
        vtable_page_sub = 0;
        scan_owner_addr = 0;
        thread_check_addr = 0;
        return true;
    }

    // Dynamic resolution for new / unlisted versions
    return resolve_dynamic_hooks(base);
}

bool valid_page(uintptr_t page) {
    if (!vtable_page || !vtable_page_sub) return false;
    return page && read<uintptr_t>(page) == base + vtable_page &&
        read<uintptr_t>(read<uintptr_t>(page + 0x18)) == base + vtable_page_sub && read<uintptr_t>(page + 0x88);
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
