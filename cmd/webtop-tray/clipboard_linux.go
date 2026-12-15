//go:build linux

package main

/*
#cgo pkg-config: gtk+-3.0
#include <gtk/gtk.h>
#include <stdlib.h>

// The systray library owns the GTK main thread. Queue the clipboard write as
// an idle callback so it runs there instead of on a Go thread.
static gboolean set_clipboard(gpointer data) {
	gtk_clipboard_set_text(gtk_clipboard_get(GDK_SELECTION_CLIPBOARD), (const char *)data, -1);
	g_free(data);
	return G_SOURCE_REMOVE;
}

static void clipboard_set(const char *text) {
	g_idle_add(set_clipboard, g_strdup(text));
}
*/
import "C"

import (
	"errors"
	"unsafe"
)

func copyToClipboard(text string) error {
	if text == "" {
		return errors.New("empty clipboard text")
	}
	c := C.CString(text)
	defer C.free(unsafe.Pointer(c))
	C.clipboard_set(c)
	return nil
}
