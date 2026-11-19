#include <windows.h>
#include <cstdint>
#include <cstdio>
#include <cstdlib>
#include "../third_party/minhook/include/MinHook.h"

extern "C" {
void* wx_original_0 = nullptr;
void* wx_original_1 = nullptr;
void* wx_original_2 = nullptr;
void* wx_original_3 = nullptr;
void wx_hook_0();
void wx_hook_1();
struct HookFrame { uint64_t rcx, rdx, r8, r9, rsp; };
volatile unsigned observed = 0;
void wx_on_hook(HookFrame* frame, unsigned id) {
    if (id == 0 && (frame->rcx != 1 || frame->rdx != 2 || frame->r8 != 3 || frame->r9 != 4 || *reinterpret_cast<uint64_t*>(frame->rsp + 40) != 5)) std::abort();
    // Exercise calls and SSE calculations before the original function runs.
    volatile double value = GetTickCount64() * 1.25;
    if (value >= 0) ++observed;
}
}
__declspec(noinline) uint64_t integers(uint64_t a, uint64_t b, uint64_t c, uint64_t d, uint64_t e, uint64_t f, uint64_t g, uint64_t h) {
    return a + 2*b + 3*c + 4*d + 5*e + 6*f + 7*g + 8*h;
}
__declspec(noinline) double floats(double a, double b, double c, double d, double e, double f, double g, double h) {
    return a + 2*b + 3*c + 4*d + 5*e + 6*f + 7*g + 8*h;
}
int main() {
    auto require = [](bool ok) { if (!ok) std::abort(); };
    require(MH_Initialize() == MH_OK);
    require(MH_CreateHook(reinterpret_cast<void*>(&integers), reinterpret_cast<void*>(&wx_hook_0), &wx_original_0) == MH_OK);
    require(MH_CreateHook(reinterpret_cast<void*>(&floats), reinterpret_cast<void*>(&wx_hook_1), &wx_original_1) == MH_OK);
    require(MH_EnableHook(MH_ALL_HOOKS) == MH_OK);
    volatile auto int_call = &integers;
    volatile auto float_call = &floats;
    for (int i = 0; i < 10000; ++i) {
        require(int_call(1,2,3,4,5,6,7,8) == 204);
        require(float_call(1,2,3,4,5,6,7,8) == 204.0);
    }
    require(observed == 20000);
    require(MH_DisableHook(MH_ALL_HOOKS) == MH_OK);
    require(MH_Uninitialize() == MH_OK);
    require(int_call(1,2,3,4,5,6,7,8) == 204);
    std::puts("NATIVE_HOOK_ABI_OK integer/SSE/stack arguments and return values; 20000 calls; clean detach");
}
