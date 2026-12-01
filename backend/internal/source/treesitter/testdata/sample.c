#include <stdio.h>

/** The largest trim. */
#define MAX_TRIM 64

#define SQUARE(x) ((x) * (x))

/** A trim engine. */
struct engine {
    int level; /* the level */
    int cache[8];
};

typedef struct engine engine_t;

enum mode { MODE_FAST, MODE_SLOW };

/// Applies a trim.
int engine_apply(struct engine *e, int amount) {
    return e->level + amount;
}

// Resets the engine.
static void engine_reset(struct engine *e) {
    e->level = 0;
}

int engine_level(const struct engine *e);

static const int limit = 3;
