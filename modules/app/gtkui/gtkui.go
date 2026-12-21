// modules/app/gtkui/gtkui.go
// Minimal hand-written GTK 4 binding: just the widgets and calls the dashboard window uses.
// Used by the native GUI (modules/app); depends only on the system GTK 4 library via cgo.
package gtkui

/*
#cgo pkg-config: gtk4
#cgo CFLAGS: -Wno-deprecated-declarations
#include <gtk/gtk.h>
#include <stdlib.h>

// Trampolines: C callbacks forward to the exported Go functions below.
extern void goActivate(void *data);
extern void goButtonClicked(void *data);
extern void goCheckToggled(void *data);
extern gboolean goCloseRequest(void *data);
extern gboolean goTick(void *data);

static void activate_cb(GtkApplication *app, void *data) { goActivate(data); }
static void clicked_cb(GtkButton *btn, void *data) { goButtonClicked(data); }
static void toggled_cb(GtkCheckButton *btn, void *data) { goCheckToggled(data); }
static gboolean close_cb(GtkWindow *win, void *data) { return goCloseRequest(data); }
static gboolean tick_cb(void *data) { return goTick(data); }

static void connect_activate(void *app) {
	g_signal_connect(app, "activate", G_CALLBACK(activate_cb), NULL);
}
static void connect_clicked(void *btn, void *data) {
	g_signal_connect(btn, "clicked", G_CALLBACK(clicked_cb), data);
}
static void connect_toggled(void *btn, void *data) {
	g_signal_connect(btn, "toggled", G_CALLBACK(toggled_cb), data);
}
static void connect_close_request(void *win, void *data) {
	g_signal_connect(win, "close-request", G_CALLBACK(close_cb), data);
}
static void add_timeout(int ms) {
	g_timeout_add(ms, (GSourceFunc)tick_cb, NULL);
}
static GtkCssProvider *app_css_provider = NULL;
static void add_css_for_display(const char *css) {
	if (app_css_provider == NULL) {
		app_css_provider = gtk_css_provider_new();
		gtk_style_context_add_provider_for_display(
			gdk_display_get_default(), GTK_STYLE_PROVIDER(app_css_provider),
			GTK_STYLE_PROVIDER_PRIORITY_APPLICATION);
	}
	gtk_css_provider_load_from_string(app_css_provider, css);
}
*/
import "C"

import (
	"unsafe"
)

// --- callback registries (single-threaded: all calls happen on the GTK thread) ---

var (
	activateFn      func()
	clickedHandlers = make(map[unsafe.Pointer]func())
	closeHandlers   = make(map[unsafe.Pointer]func() bool)
	toggledHandlers = make(map[unsafe.Pointer]func())
	tickFn          func() bool
)

//export goActivate
func goActivate(data unsafe.Pointer) {
	if activateFn != nil {
		activateFn()
	}
}

//export goButtonClicked
func goButtonClicked(data unsafe.Pointer) {
	if fn := clickedHandlers[data]; fn != nil {
		fn()
	}
}

//export goCheckToggled
func goCheckToggled(data unsafe.Pointer) {
	if fn := toggledHandlers[data]; fn != nil {
		fn()
	}
}

//export goCloseRequest
func goCloseRequest(data unsafe.Pointer) C.gboolean {
	if fn := closeHandlers[data]; fn != nil && fn() {
		return C.TRUE
	}
	return C.FALSE
}

//export goTick
func goTick(data unsafe.Pointer) C.gboolean {
	if tickFn != nil && tickFn() {
		return C.TRUE
	}
	return C.FALSE
}

// TimeoutAdd runs f every ms milliseconds until f returns false. Only one
// repeating timeout is supported, which is all the dashboard needs.
func TimeoutAdd(ms int, f func() bool) {
	tickFn = f
	C.add_timeout(C.int(ms))
}

// --- Widget ---

// Widget is the base type wrapping a GtkWidget pointer.
type Widget struct {
	p unsafe.Pointer
}

// Widgetter is implemented by every widget type in this package.
type Widgetter interface {
	gtkWidget() *Widget
}

func (w *Widget) gtkWidget() *Widget { return w }

func (w *Widget) c() *C.GtkWidget { return (*C.GtkWidget)(w.p) }

func (w *Widget) SetVisible(v bool) { C.gtk_widget_set_visible(w.c(), cBool(v)) }

func (w *Widget) SetHExpand(v bool) { C.gtk_widget_set_hexpand(w.c(), cBool(v)) }

func (w *Widget) SetMarginTop(px int) { C.gtk_widget_set_margin_top(w.c(), C.int(px)) }

func (w *Widget) SetMarginBottom(px int) { C.gtk_widget_set_margin_bottom(w.c(), C.int(px)) }

func (w *Widget) SetMarginStart(px int) { C.gtk_widget_set_margin_start(w.c(), C.int(px)) }

func (w *Widget) SetMarginEnd(px int) { C.gtk_widget_set_margin_end(w.c(), C.int(px)) }

func (w *Widget) AddCSSClass(class string) {
	cs := C.CString(class)
	defer C.free(unsafe.Pointer(cs))
	C.gtk_widget_add_css_class(w.c(), cs)
}

func (w *Widget) RemoveCSSClass(class string) {
	cs := C.CString(class)
	defer C.free(unsafe.Pointer(cs))
	C.gtk_widget_remove_css_class(w.c(), cs)
}

func (w *Widget) SetTooltipText(text string) {
	cs := C.CString(text)
	defer C.free(unsafe.Pointer(cs))
	C.gtk_widget_set_tooltip_text(w.c(), cs)
}

// AddCSS loads a CSS snippet and applies it application-wide for the
// default display. A single provider is reused: calling AddCSS again
// replaces the previous stylesheet (used to switch light/dark themes).
func (w *Widget) AddCSS(css string) {
	cs := C.CString(css)
	defer C.free(unsafe.Pointer(cs))
	C.add_css_for_display(cs)
}

func cBool(v bool) C.gboolean {
	if v {
		return C.TRUE
	}
	return C.FALSE
}

func cString(s string) *C.char { return C.CString(s) }

func freeString(s *C.char) { C.free(unsafe.Pointer(s)) }

// --- Label ---

// Label wraps a GtkLabel.
type Label struct{ Widget }

func NewLabel(text string) *Label {
	cs := cString(text)
	defer freeString(cs)
	return &Label{Widget{p: unsafe.Pointer(C.gtk_label_new(cs))}}
}

func (l *Label) SetText(text string) {
	cs := cString(text)
	defer freeString(cs)
	C.gtk_label_set_text((*C.GtkLabel)(l.p), cs)
}

func (l *Label) SetXAlign(align float32) {
	C.gtk_label_set_xalign((*C.GtkLabel)(l.p), C.gfloat(align))
}

func (l *Label) SetWrap(wrap bool) {
	C.gtk_label_set_wrap((*C.GtkLabel)(l.p), cBool(wrap))
}

// --- Button ---

// Button wraps a GtkButton.
type Button struct{ Widget }

func NewButtonFromIconName(iconName string) *Button {
	cs := cString(iconName)
	defer freeString(cs)
	return &Button{Widget{p: unsafe.Pointer(C.gtk_button_new_from_icon_name(cs))}}
}

func NewButtonWithLabel(text string) *Button {
	cs := cString(text)
	defer freeString(cs)
	return &Button{Widget{p: unsafe.Pointer(C.gtk_button_new_with_label(cs))}}
}

// ConnectClicked registers f to run when the button is activated.
func (b *Button) ConnectClicked(f func()) {
	clickedHandlers[b.p] = f
	C.connect_clicked(b.p, b.p)
}

// --- CheckButton ---

// CheckButton wraps a GtkCheckButton.
type CheckButton struct{ Widget }

func NewCheckButtonWithLabel(text string) *CheckButton {
	cs := cString(text)
	defer freeString(cs)
	return &CheckButton{Widget{p: unsafe.Pointer(C.gtk_check_button_new_with_label(cs))}}
}

func (c *CheckButton) SetActive(active bool) {
	C.gtk_check_button_set_active((*C.GtkCheckButton)(c.p), cBool(active))
}

func (c *CheckButton) GetActive() bool {
	return C.gtk_check_button_get_active((*C.GtkCheckButton)(c.p)) == C.TRUE
}

// ConnectToggled registers f to run when the checked state changes.
func (c *CheckButton) ConnectToggled(f func()) {
	toggledHandlers[c.p] = f
	C.connect_toggled(c.p, c.p)
}

// --- LinkButton ---

// LinkButton wraps a GtkLinkButton: a clickable label that opens uri in
// the default browser (handled by GTK, no shell-out needed).
type LinkButton struct{ Widget }

func NewLinkButtonWithURI(uri, text string) *LinkButton {
	cu := cString(uri)
	defer freeString(cu)
	ct := cString(text)
	defer freeString(ct)
	return &LinkButton{Widget{p: unsafe.Pointer(C.gtk_link_button_new_with_label(cu, ct))}}
}

// --- Frame ---

// Frame wraps a GtkFrame: a titled block grouping related widgets.
type Frame struct{ Widget }

func NewFrame(title string) *Frame {
	ct := cString(title)
	defer freeString(ct)
	return &Frame{Widget{p: unsafe.Pointer(C.gtk_frame_new(ct))}}
}

func (f *Frame) SetChild(child Widgetter) {
	C.gtk_frame_set_child((*C.GtkFrame)(f.p), child.gtkWidget().c())
}

// --- Separator ---

// Separator wraps a GtkSeparator.
type Separator struct{ Widget }

func NewSeparator(vertical bool) *Separator {
	var orientation C.GtkOrientation = C.GTK_ORIENTATION_HORIZONTAL
	if vertical {
		orientation = C.GTK_ORIENTATION_VERTICAL
	}
	return &Separator{Widget{p: unsafe.Pointer(C.gtk_separator_new(orientation))}}
}

// --- Box ---

// Box wraps a GtkBox.
type Box struct{ Widget }

func NewBox(vertical bool, spacing int) *Box {
	var orientation C.GtkOrientation = C.GTK_ORIENTATION_HORIZONTAL
	if vertical {
		orientation = C.GTK_ORIENTATION_VERTICAL
	}
	return &Box{Widget{p: unsafe.Pointer(C.gtk_box_new(orientation, C.int(spacing)))}}
}

// Append adds child at the end of the box.
func (b *Box) Append(child Widgetter) {
	C.gtk_box_append((*C.GtkBox)(b.p), child.gtkWidget().c())
}

// --- ProgressBar ---

// ProgressBar wraps a GtkProgressBar.
type ProgressBar struct{ Widget }

func NewProgressBar() *ProgressBar {
	return &ProgressBar{Widget{p: unsafe.Pointer(C.gtk_progress_bar_new())}}
}

func (b *ProgressBar) SetFraction(fraction float64) {
	C.gtk_progress_bar_set_fraction((*C.GtkProgressBar)(b.p), C.gdouble(fraction))
}

func (b *ProgressBar) SetShowText(show bool) {
	C.gtk_progress_bar_set_show_text((*C.GtkProgressBar)(b.p), cBool(show))
}

// --- ScrolledWindow ---

// ScrolledWindow wraps a GtkScrolledWindow.
type ScrolledWindow struct{ Widget }

func NewScrolledWindow() *ScrolledWindow {
	return &ScrolledWindow{Widget{p: unsafe.Pointer(C.gtk_scrolled_window_new())}}
}

func (s *ScrolledWindow) SetChild(child Widgetter) {
	C.gtk_scrolled_window_set_child((*C.GtkScrolledWindow)(s.p), child.gtkWidget().c())
}

// --- Stack and StackSidebar ---

// Stack wraps a GtkStack.
type Stack struct{ Widget }

func NewStack() *Stack {
	return &Stack{Widget{p: unsafe.Pointer(C.gtk_stack_new())}}
}

// AddTitled adds a page with the given name and sidebar title.
func (s *Stack) AddTitled(child Widgetter, name, title string) {
	cn, ct := cString(name), cString(title)
	defer freeString(cn)
	defer freeString(ct)
	C.gtk_stack_add_titled((*C.GtkStack)(s.p), child.gtkWidget().c(), cn, ct)
}

// StackSidebar wraps a GtkStackSidebar.
type StackSidebar struct{ Widget }

func NewStackSidebar() *StackSidebar {
	return &StackSidebar{Widget{p: unsafe.Pointer(C.gtk_stack_sidebar_new())}}
}

func (s *StackSidebar) SetStack(stack *Stack) {
	C.gtk_stack_sidebar_set_stack((*C.GtkStackSidebar)(s.p), (*C.GtkStack)(stack.p))
}

// --- HeaderBar ---

// HeaderBar wraps a GtkHeaderBar.
type HeaderBar struct{ Widget }

func NewHeaderBar() *HeaderBar {
	return &HeaderBar{Widget{p: unsafe.Pointer(C.gtk_header_bar_new())}}
}

func (h *HeaderBar) PackStart(child Widgetter) {
	C.gtk_header_bar_pack_start((*C.GtkHeaderBar)(h.p), child.gtkWidget().c())
}

func (h *HeaderBar) PackEnd(child Widgetter) {
	C.gtk_header_bar_pack_end((*C.GtkHeaderBar)(h.p), child.gtkWidget().c())
}

// --- Application and ApplicationWindow ---

// Application wraps a GtkApplication.
type Application struct{ p unsafe.Pointer }

// NewApplication creates the application with the given desktop id.
func NewApplication(id string) *Application {
	cs := cString(id)
	defer freeString(cs)
	return &Application{p: unsafe.Pointer(C.gtk_application_new(cs, C.G_APPLICATION_DEFAULT_FLAGS))}
}

// ConnectActivate registers f to run when the application is activated
// (the window should be built and presented there).
func (a *Application) ConnectActivate(f func()) {
	activateFn = f
	C.connect_activate(a.p)
}

// Run runs the GtkApplication main loop and returns its exit status. args
// should not carry options meant for GTK (only argv[0] is expected).
func (a *Application) Run(args []string) int {
	argc := C.int(len(args))
	cargv := make([]*C.char, len(args))
	for i, arg := range args {
		cargv[i] = cString(arg)
		defer freeString(cargv[i])
	}
	var argv **C.char
	if len(cargv) > 0 {
		argv = &cargv[0]
	}
	status := C.g_application_run((*C.GApplication)(a.p), argc, argv)
	return int(status)
}

// ApplicationWindow wraps a GtkApplicationWindow.
type ApplicationWindow struct{ Widget }

// NewApplicationWindow creates a window belonging to app.
func NewApplicationWindow(app *Application) *ApplicationWindow {
	return &ApplicationWindow{Widget{p: unsafe.Pointer(C.gtk_application_window_new((*C.GtkApplication)(app.p)))}}
}

func (w *ApplicationWindow) SetTitle(title string) {
	cs := cString(title)
	defer freeString(cs)
	C.gtk_window_set_title((*C.GtkWindow)(w.p), cs)
}

func (w *ApplicationWindow) SetDefaultSize(width, height int) {
	C.gtk_window_set_default_size((*C.GtkWindow)(w.p), C.int(width), C.int(height))
}

func (w *ApplicationWindow) Present() {
	C.gtk_window_present((*C.GtkWindow)(w.p))
}

func (w *ApplicationWindow) SetChild(child Widgetter) {
	C.gtk_window_set_child((*C.GtkWindow)(w.p), child.gtkWidget().c())
}

func (w *ApplicationWindow) SetTitlebar(bar Widgetter) {
	C.gtk_window_set_titlebar((*C.GtkWindow)(w.p), bar.gtkWidget().c())
}

// ConnectCloseRequest registers f to run when the window is asked to close.
// Returning true from f cancels the close; false lets it proceed.
func (w *ApplicationWindow) ConnectCloseRequest(f func() bool) {
	closeHandlers[w.p] = f
	C.connect_close_request(w.p, w.p)
}
