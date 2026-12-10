#include "runtime.h"
#include <algorithm>
#include <cstring>
#include <sstream>

namespace liteapp {
struct Execution { CommandHeader header; std::wstring code; uint64_t created; };
static std::mutex execution_mutex;
static std::deque<std::shared_ptr<Execution>> scheduled;
static std::map<uint64_t,std::shared_ptr<Execution>> retained;
static std::set<uintptr_t> pages;
static uintptr_t scan_cursor=0;
static std::string address(uintptr_t value) { std::ostringstream s; s<<"0x"<<std::hex<<value; return s.str(); }
void scan_pages() {
    if (!scan_owner_addr || !vtable_page) return;
    auto owner=read<uintptr_t>(base+scan_owner_addr);
    if (!owner || (owner & 0xfffffffc00000000ull)!=owner) return;
    for (auto it=pages.begin();it!=pages.end();) { if (!valid_page(*it)) it=pages.erase(it); else ++it; }
    auto begin=owner & 0xffffffff00000000ull, end=begin+0x100000000ull;
    uintptr_t cursor=scan_cursor ? scan_cursor : begin;
    size_t scanned=0; std::vector<unsigned char> buffer(64*1024);
    while (cursor<end && scanned<(256u<<20)) {
        MEMORY_BASIC_INFORMATION region{};
        if (!VirtualQuery(reinterpret_cast<void*>(cursor),&region,sizeof(region))) break;
        auto next=reinterpret_cast<uintptr_t>(region.BaseAddress)+region.RegionSize;
        if (next<=cursor) break;
        if (region.State==MEM_COMMIT && (region.Protect & (PAGE_READWRITE|PAGE_WRITECOPY)) && !(region.Protect&PAGE_GUARD)) {
            auto limit=std::min<uintptr_t>(next,end);
            for (;cursor<limit && scanned<(256u<<20);) {
                auto bytes=std::min<size_t>(buffer.size(),limit-cursor);
                if (read_memory(cursor,buffer.data(),bytes)) {
                    for (size_t at=0;at+8<=bytes;at+=8) {
                        uintptr_t candidate; std::memcpy(&candidate,buffer.data()+at,8);
                        if (candidate==base+vtable_page && pages.size()<32 && valid_page(cursor+at)) pages.insert(cursor+at);
                    }
                }
                cursor+=bytes; scanned+=bytes;
            }
            if (cursor<limit) break;
        }
        cursor=next;
    }
    scan_cursor=cursor<end ? cursor : 0;
    std::string list;
    for (auto page:pages) { if (!list.empty()) list+=','; list+=quote(address(page)); }
    emit("{\"kind\":\"pages\",\"pages\":["+list+"]}");
    if (!main_thread) main_thread=browser_thread();
}
void queue_execution(const CommandHeader& header,const std::wstring& code) {
    std::lock_guard<std::mutex> lock(execution_mutex);
    if (retained.size()>=32 || scheduled.size()>=32 || !valid_page(header.page)) {
        emit("{\"kind\":\"page_invalid\",\"call\":"+std::to_string(header.call)+"}"); return;
    }
    auto execution=std::make_shared<Execution>(Execution{header,code,GetTickCount64()});
    retained[header.call]=execution; scheduled.push_back(execution);
}
void release_execution(uint64_t call) {
    std::lock_guard<std::mutex> lock(execution_mutex);
    retained.erase(call);
}
void clear_executions() {
    std::lock_guard<std::mutex> lock(execution_mutex);
    scheduled.clear(); retained.clear(); pages.clear();
}
void pump() {
    static thread_local bool running=false;
    if (running) return;
    std::shared_ptr<Execution> execution;
    {
        std::lock_guard<std::mutex> lock(execution_mutex);
        auto now=GetTickCount64();
        for (auto it=retained.begin();it!=retained.end();) { if (now-it->second->created>30000) it=retained.erase(it); else ++it; }
        if (scheduled.empty()) return;
        execution=scheduled.front(); scheduled.pop_front();
    }
    if (!valid_page(execution->header.page) || !entries[3].offset || !entries[4].offset) {
        emit("{\"kind\":\"page_invalid\",\"call\":"+std::to_string(execution->header.call)+"}"); return;
    }
    using Allocate=void*(*)(uint64_t);
    using Execute=void(*)(void*,void*,uint8_t,void*);
    auto allocate=reinterpret_cast<Allocate>(base+entries[4].offset);
    auto execute=reinterpret_cast<Execute>(base+entries[3].offset);
    uint64_t value[3]={reinterpret_cast<uintptr_t>(execution->code.data()),execution->code.size(),(execution->code.size()+1)|0x8000000000000000ull};
    auto callback=static_cast<uint64_t*>(allocate(40));
    if (!callback) { ++read_failures; return; }
    std::memset(callback,0,40); callback[0]=1;
    callback[1]=base+entries[5].offset; callback[2]=base+entries[6].offset; callback[3]=base+entries[7].offset;
    running=true;
    execute(reinterpret_cast<void*>(execution->header.page),value,0,&callback);
    running=false;
}
}
