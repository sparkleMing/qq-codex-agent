//go:build darwin && cgo

package main

/*
#cgo LDFLAGS: -framework IOKit -framework CoreFoundation
#include <IOKit/pwr_mgt/IOPMLib.h>
#include <IOKit/IOMessage.h>
#include <dispatch/dispatch.h>
#include <stdint.h>

extern void qqPowerEvent(uintptr_t handle, int sleeping);

// One registration for the lifetime of this LaunchAgent. Never veto sleep.
static io_connect_t qqPowerPort;
static void qqPowerNotice(void *ref, io_service_t service, natural_t kind, void *arg) {
 switch (kind) {
 case kIOMessageCanSystemSleep:
  IOAllowPowerChange(qqPowerPort, (intptr_t)arg);
  break;
 case kIOMessageSystemWillSleep:
  qqPowerEvent((uintptr_t)ref,1);
  IOAllowPowerChange(qqPowerPort, (intptr_t)arg);
  break;
 case kIOMessageSystemHasPoweredOn:
  qqPowerEvent((uintptr_t)ref,0);
  break;
 }
}
static int qqPowerStart(uintptr_t handle) {
 IONotificationPortRef port = NULL;
 io_object_t notifier = IO_OBJECT_NULL;
 qqPowerPort=IORegisterForSystemPower((void*)handle,&port,qqPowerNotice,&notifier);
 if (!qqPowerPort) return 0;
 IONotificationPortSetDispatchQueue(port,dispatch_get_global_queue(DISPATCH_QUEUE_PRIORITY_DEFAULT,0));
 return 1;
}
*/
import "C"

import "runtime/cgo"

func watchPower(m *presenceMonitor) bool {
	handle := cgo.NewHandle(m)
	if C.qqPowerStart(C.uintptr_t(handle)) == 0 {
		handle.Delete()
		return false
	}
	return true
}

//export qqPowerEvent
func qqPowerEvent(handle C.uintptr_t, sleeping C.int) {
	m := cgo.Handle(handle).Value().(*presenceMonitor)
	if sleeping != 0 {
		m.power("sleep")
	} else {
		m.power("wake")
	}
}
