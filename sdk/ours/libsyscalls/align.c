/* Memory with a big alignment, for programs that use the memory of the calculator's system (see malloc in stdlib.cpp:
   the byte before a block says how far it is from what the system gave). newlib's own version expects newlib's malloc.
   By NspireTools, public domain. */
#include <errno.h>
#include <reent.h>
#include <stdint.h>
#include <stdlib.h>
#include <string.h>

void *_memalign_r(struct _reent *r, size_t align, size_t size)
{
	(void)r;
	if (align <= 8)
		return malloc(size);
	if (align > 128 || (align & (align - 1))) {
		errno = EINVAL;
		return 0;
	}
	uint8_t *p = malloc(size + align);
	if (!p)
		return 0;
	uint8_t *q = (uint8_t *)(((uintptr_t)p + align - 1) & ~(uintptr_t)(align - 1));
	uint8_t away = p[-1];
	q[-1] = away + (q - p);		/* at most 8 + 120 */
	return q;
}
void *memalign(size_t align, size_t size) { return _memalign_r(0, align, size); }
void *aligned_alloc(size_t align, size_t size) { return _memalign_r(0, align, size); }
void *_aligned_alloc_r(struct _reent *r, size_t align, size_t size) { return _memalign_r(r, align, size); }
int posix_memalign(void **to, size_t align, size_t size)
{
	void *p = _memalign_r(0, align, size);
	if (!p)
		return align > 128 ? EINVAL : ENOMEM;
	*to = p;
	return 0;
}
