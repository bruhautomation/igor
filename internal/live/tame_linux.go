package live

import (
	"fmt"
	"os"

	"golang.org/x/sys/unix"
)

// tame sees to it that a stream which goes wrong takes neither the memory nor the time of the rest. It is done
// from outside: a shell or a system's own program that runs short of memory can set off more trouble than it saves.
func tame(pid int, android bool) {
	_ = os.WriteFile(fmt.Sprintf("/proc/%d/oom_score_adj", pid), []byte("1000"), 0)
	_ = unix.Setpriority(unix.PRIO_PROCESS, pid, 5)
	limits := map[int]uint64{unix.RLIMIT_AS: 640 << 20, unix.RLIMIT_FSIZE: 0, unix.RLIMIT_CORE: 0}
	if android { // its own library sets aside far more addresses than it uses, and it looks after an app's memory itself
		delete(limits, unix.RLIMIT_AS)
	}
	for what, most := range limits {
		_ = unix.Prlimit(pid, what, &unix.Rlimit{Cur: most, Max: most}, nil)
	}
}
