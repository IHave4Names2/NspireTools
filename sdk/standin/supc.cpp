// the few things of libstdc++ that the tests need
#include <stdlib.h>
#include <typeinfo>
#include <new>
void *operator new(size_t n) { return malloc(n); }
void *operator new(size_t n, std::align_val_t a) { return aligned_alloc((size_t)a, n); }
void operator delete(void *p, std::align_val_t) noexcept { free(p); }
void operator delete(void *p, size_t, std::align_val_t) noexcept { free(p); }
void *operator new[](size_t n) { return malloc(n); }
void operator delete(void *p) noexcept { free(p); }
void operator delete[](void *p) noexcept { free(p); }
void operator delete(void *p, size_t) noexcept { free(p); }
void operator delete[](void *p, size_t) noexcept { free(p); }
extern "C" void __cxa_pure_virtual() { abort(); }
namespace std { void __throw_length_error(const char *) { abort(); } void __throw_bad_alloc() { abort(); } void __throw_bad_array_new_length() { abort(); } }
extern "C" { void __cxa_end_cleanup() { abort(); } int __gxx_personality_v0() { return 9; } int __aeabi_unwind_cpp_pr0() { return 9; } int __aeabi_unwind_cpp_pr1() { return 9; } }
extern "C" { long rtti1[8] __asm__("_ZTVN10__cxxabiv117__class_type_infoE"), rtti2[8] __asm__("_ZTVN10__cxxabiv120__si_class_type_infoE"); }
extern "C" { void *__cxa_begin_catch(void *) { abort(); } void __cxa_end_catch() {} void __cxa_rethrow() { abort(); } } namespace std { void terminate() noexcept { abort(); } }
