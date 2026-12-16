//go:build linux

// Package gui contains the small amount of GTK integration that the webview
// wrapper does not expose: presenting the window and setting its themed icon.
package gui

/*
#cgo pkg-config: gtk+-3.0
#include <gtk/gtk.h>

static gboolean sm_present_idle(gpointer data) {
    GtkWindow *window = GTK_WINDOW(data);
    if (window != NULL) {
        gtk_window_present(window);
    }
    return G_SOURCE_REMOVE;
}

static void sm_present_later(gpointer data) {
    g_timeout_add(180, sm_present_idle, data);
}

static void sm_set_icon_name(gpointer data, const char *name) {
    GtkWindow *window = GTK_WINDOW(data);
    if (window != NULL && name != NULL) {
        gtk_window_set_icon_name(window, name);
    }
}
*/
import "C"
import "unsafe"

// PresentLater asks the GTK main loop to present the window once it is
// running. It does not block.
func PresentLater(window unsafe.Pointer) {
	if window == nil {
		return
	}
	C.sm_present_later(C.gpointer(window))
}

// SetIconName sets the window icon from the current desktop icon theme. The
// package and the per-user launcher install an icon named solakaka-sm809pro.
func SetIconName(window unsafe.Pointer, name string) {
	if window == nil || name == "" {
		return
	}
	cname := C.CString(name)
	defer C.free(unsafe.Pointer(cname))
	C.sm_set_icon_name(C.gpointer(window), cname)
}
