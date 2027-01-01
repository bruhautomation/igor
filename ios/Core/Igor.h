// What the app's Swift needs in C: the program itself, a line to it, and rings of sound that a thread
// which must not wait can fill or empty.
#ifndef IGOR_H
#define IGOR_H

#include <errno.h>
#include <stdbool.h>
#include <stdint.h>
#include <stdlib.h>
#include <string.h>
#include <sys/socket.h>
#include <sys/time.h>
#include <sys/un.h>
#include <time.h>
#include <unistd.h>

// The program, from cmd/igord/library.go.
void OpenIgorStart(const char *at, const char *state, const char *models, const char *zone);
void OpenIgorStop(void);
const char *OpenIgorVersion(void);
char *OpenIgorSaid(void);
void OpenIgorFree(char *);

// The clock both sides read, in nanoseconds.
static inline int64_t igor_now(void) {
    struct timespec t;
    clock_gettime(CLOCK_MONOTONIC, &t);
    return (int64_t)t.tv_sec * 1000000000 + t.tv_nsec;
}

/* lines */

static inline void line_ready(int fd) {
#ifdef SO_NOSIGPIPE
    int on = 1;
    setsockopt(fd, SOL_SOCKET, SO_NOSIGPIPE, &on, sizeof on);
#endif
    int room = 1 << 20;
    setsockopt(fd, SOL_SOCKET, SO_RCVBUF, &room, sizeof room);
    struct timeval soon = {5, 0}; // a program that takes nothing for so long is stuck
    setsockopt(fd, SOL_SOCKET, SO_SNDTIMEO, &soon, sizeof soon);
}

// A door at a path, or -1. A path must be short, so it is best given from the folder it is in.
static inline int line_listen(const char *path) {
    struct sockaddr_un a;
    memset(&a, 0, sizeof a);
    a.sun_family = AF_UNIX;
    if (strlen(path) >= sizeof a.sun_path) return -1;
    strcpy(a.sun_path, path);
    unlink(path);
    int fd = socket(AF_UNIX, SOCK_STREAM, 0);
    if (fd < 0) return -1;
    if (bind(fd, (struct sockaddr *)&a, sizeof a) != 0 || listen(fd, 8) != 0) {
        close(fd);
        return -1;
    }
    return fd;
}

static inline int line_accept(int door) {
    int fd;
    do fd = accept(door, NULL, NULL); while (fd < 0 && (errno == EINTR || errno == ECONNABORTED));
    if (fd >= 0) line_ready(fd);
    return fd;
}

static inline bool line_fill(int fd, void *to, size_t n) {
    for (char *p = to; n > 0;) {
        ssize_t k = recv(fd, p, n, 0);
        if (k < 0 && errno == EINTR) continue;
        if (k <= 0) return false;
        p += k;
        n -= (size_t)k;
    }
    return true;
}

static inline bool line_put(int fd, const void *from, size_t n) {
#ifdef MSG_NOSIGNAL
    int how = MSG_NOSIGNAL;
#else
    int how = 0;
#endif
    for (const char *p = from; n > 0;) {
        ssize_t k = send(fd, p, n, how);
        if (k < 0 && errno == EINTR) continue;
        if (k <= 0) return false;
        p += k;
        n -= (size_t)k;
    }
    return true;
}

// Ends what is said on a line or at a door, also for a thread that waits there.
static inline void line_end(int fd) { shutdown(fd, SHUT_RDWR); }
static inline void line_close(int fd) { close(fd); }

// What has come, at most n; 0 or less at the end.
static inline ssize_t line_some(int fd, void *to, size_t n) {
    ssize_t k;
    do k = recv(fd, to, n, 0); while (k < 0 && errno == EINTR);
    return k;
}

// Whether the other side is gone.
static inline bool line_over(int fd) {
    char c;
    return recv(fd, &c, 1, MSG_PEEK | MSG_DONTWAIT) == 0;
}

/* rings */

// One thread fills it and one empties it. A mark says which frame was at the speaker or the microphone when.
typedef struct {
    float *at;
    uint32_t room, each; // frames, a power of two; and channels
    uint64_t in, out;    // frames that ever came and went
    uint32_t turn;       // odd while the mark is being changed
    uint64_t first, got, asked;
    int64_t when;
} Ring;

static inline Ring *ring_make(uint32_t room, uint32_t each) {
    Ring *r = calloc(1, sizeof *r);
    r->room = room;
    r->each = each;
    r->at = calloc((size_t)room * each, sizeof(float));
    return r;
}

static inline uint32_t ring_full(Ring *r) {
    return (uint32_t)(__atomic_load_n(&r->in, __ATOMIC_ACQUIRE) - __atomic_load_n(&r->out, __ATOMIC_ACQUIRE));
}

// Forgets what is in it. For the side that empties it.
static inline void ring_drain(Ring *r) { __atomic_store_n(&r->out, __atomic_load_n(&r->in, __ATOMIC_ACQUIRE), __ATOMIC_RELEASE); }

static inline void ring_mark(Ring *r, uint64_t first, uint64_t got, uint64_t asked, int64_t when) {
    uint32_t t = r->turn;
    __atomic_store_n(&r->turn, t + 1, __ATOMIC_RELAXED);
    __atomic_thread_fence(__ATOMIC_RELEASE);
    __atomic_store_n(&r->first, first, __ATOMIC_RELAXED);
    __atomic_store_n(&r->got, got, __ATOMIC_RELAXED);
    __atomic_store_n(&r->asked, asked, __ATOMIC_RELAXED);
    __atomic_store_n(&r->when, when, __ATOMIC_RELAXED);
    __atomic_store_n(&r->turn, t + 2, __ATOMIC_RELEASE);
}

// When a frame is or was in the air; 0 while that is not known. A frame that was not there when the speaker
// asked for more can only follow after all it asked for.
static inline int64_t ring_when(Ring *r, uint64_t frame, double rate) {
    for (int i = 0; i < 100; i++) {
        uint32_t t = __atomic_load_n(&r->turn, __ATOMIC_ACQUIRE);
        uint64_t first = __atomic_load_n(&r->first, __ATOMIC_RELAXED), got = __atomic_load_n(&r->got, __ATOMIC_RELAXED), asked = __atomic_load_n(&r->asked, __ATOMIC_RELAXED);
        int64_t when = __atomic_load_n(&r->when, __ATOMIC_RELAXED);
        __atomic_thread_fence(__ATOMIC_ACQUIRE);
        if (t % 2 || t != __atomic_load_n(&r->turn, __ATOMIC_RELAXED)) continue;
        if (t == 0) return 0;
        double after = (double)(int64_t)(frame - first);
        if (after >= (double)got) after += (double)(asked - got);
        return when + (int64_t)(after * 1e9 / rate);
    }
    return 0;
}

// The program's sound goes in: frames of all channels, 16 bits each. The room for it must be there.
static inline uint64_t ring_put(Ring *r, const int16_t *s, uint32_t n) {
    uint64_t in = r->in;
    for (uint32_t i = 0; i < n * r->each; i++) r->at[((in * r->each) + i) % ((uint64_t)r->room * r->each)] = (float)s[i] / 32768;
    __atomic_store_n(&r->in, in + n, __ATOMIC_RELEASE);
    return in;
}

// The speaker takes n frames, whose first is heard at a time. What is not there is silence. Gives how many were.
static inline uint32_t ring_play(Ring *r, float *left, float *right, uint32_t n, int64_t when) {
    uint64_t out = r->out;
    uint32_t have = ring_full(r), k = have < n ? have : n;
    for (uint32_t i = 0; i < k; i++) {
        const float *f = r->at + (out + i) % r->room * r->each;
        left[i] = f[0];
        right[i] = f[r->each - 1];
    }
    for (uint32_t i = k; i < n; i++) left[i] = right[i] = 0;
    ring_mark(r, out, k, n, when);
    __atomic_store_n(&r->out, out + k, __ATOMIC_RELEASE);
    return k;
}

// The microphone brings n frames of one channel, whose first was in the air at a time. Without room they are lost.
static inline void ring_hear(Ring *r, const float *s, uint32_t n, int64_t when) {
    uint64_t in = r->in;
    if (ring_full(r) + n > r->room) return;
    for (uint32_t i = 0; i < n; i++) r->at[(in + i) % r->room] = s[i];
    ring_mark(r, in, n, n, when);
    __atomic_store_n(&r->in, in + n, __ATOMIC_RELEASE);
}

// Takes n frames that are there, and gives the number of the one after them.
static inline uint64_t ring_take(Ring *r, float *to, uint32_t n) {
    uint64_t out = r->out;
    for (uint32_t i = 0; i < n; i++) to[i] = r->at[(out + i) % r->room];
    __atomic_store_n(&r->out, out + n, __ATOMIC_RELEASE);
    return out + n;
}

#endif
