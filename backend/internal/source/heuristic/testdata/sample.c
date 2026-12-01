#include <stdint.h>

#define MAX_FRAME 8
#define CHECK(x) do { \
    if (!(x)) abort(); \
} while (0)

/* A CAN frame. */
typedef struct {
    uint32_t id;
    uint8_t data[8];
} can_frame_t;

typedef enum { MODE_FAST, MODE_SLOW } can_mode_t;

struct reader {
    int fd;
    int (*read)(struct reader *r);
};

static const int kTimeout = 30;

/** Decodes a frame. */
int can_decode(const uint8_t *buf, size_t len, can_frame_t *out)
{
    const char *s = "}{ }";
    if (len < 4) {
        return -1;
    }
    return 0;
}

static void helper(void) {
    can_decode(0, 0, 0);
}

int can_send(int fd, const can_frame_t *f);
