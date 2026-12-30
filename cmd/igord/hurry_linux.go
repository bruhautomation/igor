package main

import "syscall"

// hurried has the thread it is called on wait for nobody.
func hurried() { _ = syscall.Setpriority(syscall.PRIO_PROCESS, syscall.Gettid(), -10) }
