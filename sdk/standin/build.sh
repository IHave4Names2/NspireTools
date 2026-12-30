#!/bin/sh
# builds the stand-in's libraries into $1 (gcc.py and links for the tools go there too)
set -e
here=$(cd "$(dirname "$0")" && pwd); out=$1; N=${STANDIN_NEWLIB:?}; export STANDIN_NEWLIB
mkdir -p "$out/bin/lib" "$out/o"; cp "$here/gcc.py" "$out/bin/arm-none-eabi-gcc"; cp -r "$here/inc" "$out/bin/"; chmod +x "$out/bin/arm-none-eabi-gcc"
ln -sf "$(which llvm-ar)" "$out/bin/arm-none-eabi-ar"
C="clang --target=armv5te-none-eabi -mcpu=arm926ej-s -marm -mfloat-abi=soft -O2 -w -fno-builtin -ffunction-sections -fdata-sections"
R="$here/../../runner"
$C -nostdlibinc -isystem $N -c "$here/mini.c" -o "$out/o/mini.o"
$C -nostdlibinc -isystem $N -c "$here/minif.c" -o "$out/o/minif.o"
$C -c "$here/flt.c" -o "$out/o/flt.o"
$C -isystem "$R/lua/inc" -Dvsprintf=N_vsprintf -Dsprintf=N_sprintf -c "$R/lua/port.c" -o "$out/o/port.o"
$C -c "$R/lua/softfp.c" -o "$out/o/softfp.o"
"$out/bin/arm-none-eabi-gcc" -mcpu=arm926ej-s -O2 -w -fno-exceptions -c "$here/supc.cpp" -o "$out/o/supc.o"
: > "$out/o/e.s"; $C -c "$out/o/e.s" -o "$out/o/e.o"
rm -f "$out"/bin/lib/*.a
# the parts of newlib that the SDK replaces, one object each as in newlib: the wrong order of libraries must be noticed
piece() { printf '%s\n' "$2" > "$out/o/nl_$1.c"; $C -c "$out/o/nl_$1.c" -o "$out/o/nl_$1.o"; }
rm -f "$out"/o/nl_*
piece malloc 'void *_malloc_r(void *, unsigned); void _free_r(void *, void *); extern void *_impure_ptr; void *malloc(unsigned n) { return _malloc_r(_impure_ptr, n); } void free(void *p) { _free_r(_impure_ptr, p); }'
piece realloc 'void *_realloc_r(void *, void *, unsigned); extern void *_impure_ptr; void *realloc(void *p, unsigned n) { return _realloc_r(_impure_ptr, p, n); }'
piece mallocr 'void *_sbrk(int); void *_malloc_r(void *r, unsigned n) { return _sbrk(n); }'
piece freer 'void _free_r(void *r, void *p) { }'
piece reallocr 'void *_malloc_r(void *, unsigned); void *_realloc_r(void *r, void *p, unsigned n) { return _malloc_r(r, n); }'
piece callocr 'void *_malloc_r(void *, unsigned); void *_calloc_r(void *r, unsigned a, unsigned n) { return _malloc_r(r, a * n); }'
piece malignr 'void *_malloc_r(void *, unsigned); void *_memalign_r(void *r, unsigned a, unsigned n) { return _malloc_r(r, n); }'
piece aligned_alloc 'void *_memalign_r(void *, unsigned, unsigned); extern void *_impure_ptr; void *aligned_alloc(unsigned a, unsigned n) { return _memalign_r(_impure_ptr, a, n); }'
piece abort 'void _exit(int); void abort(void) { _exit(1); }'
piece fini 'void _fini(void); void __libc_fini_array(void) { _fini(); }'
piece atexit 'int atexit(void (*)(void)); extern char __libc_fini __attribute__((weak)); void __libc_fini_array(void); static void __attribute__((constructor(0))) reg(void) { if (&__libc_fini) atexit(__libc_fini_array); } void __call_exitprocs(void) { }'
llvm-ar rcs "$out/bin/lib/libc.a" "$out"/o/nl_*.o "$out/o/mini.o" "$out/o/flt.o" "$out/o/port.o" "$out/o/softfp.o"
llvm-ar rcs "$out/bin/lib/libsupc.a" "$out/o/supc.o"
llvm-ar rcs "$out/bin/lib/libgcc.a" "$out/o/e.o"; llvm-ar rcs "$out/bin/lib/libm.a" "$out/o/minif.o"
