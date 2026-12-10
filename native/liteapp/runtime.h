#pragma once
#include <windows.h>
#include <atomic>
#include <cstdint>
#include <deque>
#include <map>
#include <memory>
#include <mutex>
#include <set>
#include <string>
#include <vector>

namespace liteapp {
constexpr uint32_t protocol_version = 1;
// This result is reserved for failures before installing any hooks. Other
// nonzero worker exits cannot prove it is safe to unload the native module.
constexpr DWORD safe_start_failure = 0x574c0001;
constexpr size_t max_command_bytes = 2 << 20;
struct StartConfig { uint32_t version, parent_pid; wchar_t pipe[256]; char token[64]; };
static_assert(sizeof(StartConfig) == 584, "IPC start structure changed");
struct CommandHeader { uint32_t kind, bytes; uint64_t page, call; };
static_assert(sizeof(CommandHeader) == 24, "IPC command structure changed");
struct HookFrame { uint64_t rcx, rdx, r8, r9, rsp; };
struct Entry { uintptr_t offset; const char* signature; };
extern Entry entries[8];
extern uintptr_t base;
extern uintptr_t vtable_page;
extern uintptr_t vtable_page_sub;
extern uintptr_t thread_check_addr;
extern uintptr_t scan_owner_addr;
extern std::atomic<bool> stopping, overflow;
extern std::atomic<unsigned> active_hooks;
extern std::atomic<DWORD> main_thread;
extern std::string callback_prefix;
extern std::atomic<uint64_t> read_failures;
struct HookLease { HookLease() { ++active_hooks; } ~HookLease() { --active_hooks; } };
bool read_memory(uintptr_t address, void* output, size_t bytes);
template<class T> T read(uintptr_t address) { T value{}; if (!read_memory(address, &value, sizeof(value))) ++read_failures; return value; }
std::string string_at(uintptr_t address, size_t limit);
uintptr_t field(uintptr_t address, const std::string& key);
std::string variant_string(uintptr_t address, size_t limit);
bool verify_runtime();
bool valid_page(uintptr_t page);
DWORD browser_thread();
std::string quote(const std::string& value);
void emit(std::string value);
bool flush_events(HANDLE pipe);
void observe(HookFrame* frame, unsigned kind);
void expire_requests();
void scan_pages();
void queue_execution(const CommandHeader& header, const std::wstring& code);
void release_execution(uint64_t call);
void pump();
void clear_executions();
bool install_hooks();
bool remove_hooks();
}
