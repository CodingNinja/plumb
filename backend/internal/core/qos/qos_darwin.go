//go:build darwin && cgo

package qos

/*
#include <pthread.h>
#include <pthread/qos.h>

static int plumb_thread_utility(void) { return pthread_set_qos_class_self_np(QOS_CLASS_UTILITY, 0); }
static int plumb_thread_class(void) { return (int)qos_class_self(); }
static int plumb_class_utility(void) { return (int)QOS_CLASS_UTILITY; }
*/
import "C"

import "syscall"

// lowerThread puts the calling OS thread in the utility QoS class.
func lowerThread() error {
	if rc := C.plumb_thread_utility(); rc != 0 {
		return syscall.Errno(rc)
	}
	return nil
}

// threadClass is the calling OS thread's QoS class and the utility class's value (tests).
func threadClass() (current, utility int) {
	return int(C.plumb_thread_class()), int(C.plumb_class_utility())
}
