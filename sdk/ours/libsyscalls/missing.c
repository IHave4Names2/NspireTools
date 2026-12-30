/* Things the C library may ask for and the calculator does not have. They only fail politely.
   By NspireTools, public domain. */
#include <errno.h>
#include <stddef.h>
#undef errno
extern int errno;
#define NO(name) int name() { errno = ENOSYS; return -1; }
NO(_fcntl) NO(_fork) NO(_wait) NO(_chown) NO(_chmod) NO(_readlink) NO(_symlink) NO(_mkdir) NO(_utime)
void *_sbrk(ptrdiff_t n) { (void)n; errno = ENOMEM; return (void *)-1; }
