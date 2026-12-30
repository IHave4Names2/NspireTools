/* a file of its own, because programs define some of these themselves */
#include <math.h>
float sqrtf(float x) { return sqrt(x); } float sinf(float x) { return sin(x); } float cosf(float x) { return cos(x); } float powf(float x, float y) { return pow(x, y); } float fabsf(float x) { return x < 0 ? -x : x; }
