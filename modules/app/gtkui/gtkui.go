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
extern gboolean goIdle(void *data);
extern void goDrawChart(void *data, cairo_t *cr, int width, int height);
extern void goDrawDot(void *data, cairo_t *cr, int width, int height);
extern void goDrawDonut(void *data, cairo_t *cr, int width, int height);

static void activate_cb(GtkApplication *app, void *data) { goActivate(data); }
static void clicked_cb(GtkButton *btn, void *data) { goButtonClicked(data); }
static void toggled_cb(GtkCheckButton *btn, void *data) { goCheckToggled(data); }
static gboolean close_cb(GtkWindow *win, void *data) { return goCloseRequest(data); }
static gboolean tick_cb(void *data) { return goTick(data); }
static gboolean idle_cb(void *data) { return goIdle(data); }
static guint add_idle(guint id) { return g_idle_add(idle_cb, GUINT_TO_POINTER(id)); }
static void chart_draw_cb(GtkDrawingArea *area, cairo_t *cr, int width, int height, gpointer data) {
	goDrawChart(data, cr, width, height);
}
static void dot_draw_cb(GtkDrawingArea *area, cairo_t *cr, int width, int height, gpointer data) {
	goDrawDot(data, cr, width, height);
}
static void donut_draw_cb(GtkDrawingArea *area, cairo_t *cr, int width, int height, gpointer data) {
	goDrawDonut(data, cr, width, height);
}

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
static GtkWidget *new_chart_widget(int height) {
	GtkWidget *w = gtk_drawing_area_new();
	gtk_widget_set_hexpand(w, TRUE);
	gtk_widget_set_vexpand(w, TRUE);
	gtk_widget_set_size_request(w, -1, height);
	return w;
}
static GtkWidget *new_square_widget(int size) {
	GtkWidget *w = gtk_drawing_area_new();
	gtk_widget_set_halign(w, GTK_ALIGN_CENTER);
	gtk_widget_set_valign(w, GTK_ALIGN_CENTER);
	gtk_widget_set_hexpand(w, FALSE);
	gtk_widget_set_vexpand(w, FALSE);
	gtk_widget_set_size_request(w, size, size);
	return w;
}
static void set_dot_draw_data(GtkWidget *w, void *data) {
	gtk_drawing_area_set_draw_func(GTK_DRAWING_AREA(w), dot_draw_cb, data, NULL);
}
static void set_donut_draw_data(GtkWidget *w, void *data) {
	gtk_drawing_area_set_draw_func(GTK_DRAWING_AREA(w), donut_draw_cb, data, NULL);
}
static void draw_dot(cairo_t *cr, int width, int height, double r, double g, double b) {
	double side = width < height ? width : height;
	double radius = side / 2.0 - 1.0;
	if (radius <= 0.5) return;
	cairo_arc(cr, width / 2.0, height / 2.0, radius, 0, 6.283185307179586);
	cairo_set_source_rgba(cr, r, g, b, 1.0);
	cairo_fill(cr);
}
static void draw_donut(cairo_t *cr, int width, int height, const double *vals, int n,
		const double *colors, double tr, double tg, double tb,
		double ar, double ag, double ab, const char *center) {
	double side = width < height ? width : height;
	double radius = side / 2.0 - 6.0;
	if (radius <= 4.0) return;
	double thickness = radius * 0.30;
	double mid = radius - thickness / 2.0;
	double cx = width / 2.0;
	double cy = height / 2.0;
	double total = 0.0;
	for (int i = 0; i < n; i++) {
		if (vals != NULL && vals[i] > 0) total += vals[i];
	}
	cairo_set_line_width(cr, thickness);
	cairo_set_source_rgba(cr, tr, tg, tb, 1.0);
	cairo_arc(cr, cx, cy, mid, 0, 6.283185307179586);
	cairo_stroke(cr);
	if (total > 0 && vals != NULL && colors != NULL) {
		double start = -1.5707963267948966;
		double gap = n > 1 ? 0.025 : 0.0;
		for (int i = 0; i < n; i++) {
			if (vals[i] <= 0) continue;
			double sweep = 6.283185307179586 * vals[i] / total;
			double g = sweep > gap * 2.0 ? gap : 0.0;
			cairo_set_line_width(cr, thickness);
			cairo_set_source_rgba(cr, colors[i*3], colors[i*3+1], colors[i*3+2], 1.0);
			cairo_set_line_cap(cr, CAIRO_LINE_CAP_BUTT);
			cairo_arc(cr, cx, cy, mid, start + g, start + sweep - g);
			cairo_stroke(cr);
			start += sweep;
		}
	}
	if (center != NULL && center[0] != '\0') {
		cairo_select_font_face(cr, "Sans", CAIRO_FONT_SLANT_NORMAL, CAIRO_FONT_WEIGHT_BOLD);
		double fs = radius * 0.33;
		if (fs < 10.0) fs = 10.0;
		cairo_set_font_size(cr, fs);
		cairo_text_extents_t ext;
		cairo_text_extents(cr, center, &ext);
		double maxw = 2.0 * (radius - thickness) - 6.0;
		if (maxw > 0 && ext.width > maxw) {
			fs = fs * maxw / ext.width;
			if (fs < 8.0) fs = 8.0;
			cairo_set_font_size(cr, fs);
			cairo_text_extents(cr, center, &ext);
		}
		cairo_set_source_rgba(cr, ar, ag, ab, 1.0);
		double tx = cx - ext.width / 2.0 - ext.x_bearing;
		double ty = cy - ext.height / 2.0 - ext.y_bearing;
		cairo_move_to(cr, tx, ty);
		cairo_show_text(cr, center);
		cairo_new_path(cr);
	}
}
static GtkWidget *new_drop_down(char **items) {
	GtkStringList *list = gtk_string_list_new((const char * const *)items);
	GtkSingleSelection *sel = gtk_single_selection_new(G_LIST_MODEL(list));
	// gtk_drop_down_new takes full ownership of the model.
	GtkWidget *w = gtk_drop_down_new(G_LIST_MODEL(sel), NULL);
	gtk_widget_set_hexpand(w, FALSE);
	return w;
}
static GtkWidget *new_flow_box(void) {
	GtkWidget *w = gtk_flow_box_new();
	gtk_flow_box_set_selection_mode(GTK_FLOW_BOX(w), GTK_SELECTION_NONE);
	gtk_flow_box_set_homogeneous(GTK_FLOW_BOX(w), FALSE);
	gtk_flow_box_set_min_children_per_line(GTK_FLOW_BOX(w), 1);
	gtk_flow_box_set_max_children_per_line(GTK_FLOW_BOX(w), 6);
	gtk_flow_box_set_column_spacing(GTK_FLOW_BOX(w), 12);
	gtk_flow_box_set_row_spacing(GTK_FLOW_BOX(w), 12);
	gtk_widget_set_hexpand(w, TRUE);
	gtk_widget_set_valign(w, GTK_ALIGN_START);
	return w;
}
static void flow_box_append_child(GtkWidget *w, GtkWidget *child) {
	gtk_flow_box_append(GTK_FLOW_BOX(w), child);
}
static void flow_box_clear(GtkWidget *w) {
	gtk_flow_box_remove_all(GTK_FLOW_BOX(w));
}
static guint drop_down_selected(GtkWidget *w) {
	return gtk_drop_down_get_selected(GTK_DROP_DOWN(w));
}
static void drop_down_select(GtkWidget *w, guint pos) {
	gtk_drop_down_set_selected(GTK_DROP_DOWN(w), pos);
}
static GtkWidget *new_entry_widget(const char *text) {
	GtkWidget *e = gtk_entry_new();
	gtk_editable_set_text(GTK_EDITABLE(e), text);
	gtk_widget_set_hexpand(e, TRUE);
	return e;
}
static void entry_set_text(GtkWidget *w, const char *text) {
	gtk_editable_set_text(GTK_EDITABLE(w), text);
}
static void entry_set_placeholder(GtkWidget *w, const char *text) {
	gtk_entry_set_placeholder_text(GTK_ENTRY(w), text);
}
static void label_set_selectable(GtkWidget *w, gboolean selectable) {
	gtk_label_set_selectable(GTK_LABEL(w), selectable);
}
static const char *entry_get_text(GtkWidget *w) {
	return gtk_editable_get_text(GTK_EDITABLE(w));
}
static void set_chart_draw_data(GtkWidget *w, void *data) {
	gtk_drawing_area_set_draw_func(GTK_DRAWING_AREA(w), chart_draw_cb, data, NULL);
}
static void queue_redraw_widget(GtkWidget *w) { gtk_widget_queue_draw(w); }
static void stack_set_crossfade(void *stack, guint ms) {
	gtk_stack_set_transition_type(GTK_STACK(stack), GTK_STACK_TRANSITION_TYPE_CROSSFADE);
	gtk_stack_set_transition_duration(GTK_STACK(stack), ms);
}
static GtkWidget *new_picture_from_file(const char *path, int size) {
	GError *err = NULL;
	GFile *file = g_file_new_for_path(path);
	GdkTexture *texture = gdk_texture_new_from_file(file, &err);
	g_object_unref(file);
	if (texture == NULL) {
		if (err != NULL) g_error_free(err);
		return NULL;
	}
	GtkWidget *pic = gtk_picture_new_for_paintable(GDK_PAINTABLE(texture));
	g_object_unref(texture);
	gtk_picture_set_content_fit(GTK_PICTURE(pic), GTK_CONTENT_FIT_COVER);
	gtk_picture_set_can_shrink(GTK_PICTURE(pic), TRUE);
	gtk_widget_set_size_request(pic, size, size);
	return pic;
}
static void set_clipboard_text(GtkWidget *w, const char *text) {
	GdkClipboard *cb = gtk_widget_get_clipboard(w);
	if (cb != NULL) gdk_clipboard_set_text(cb, text);
}
static int window_is_minimized(GtkWindow *win) {
	GdkSurface *surface = gtk_native_get_surface(GTK_NATIVE(win));
	if (surface == NULL || !GDK_IS_TOPLEVEL(surface)) return 0;
	return (gdk_toplevel_get_state(GDK_TOPLEVEL(surface)) & GDK_TOPLEVEL_STATE_MINIMIZED) != 0;
}
static double chart_clamp(double v, double max) {
	if (v < 0) return 0;
	if (v > max) return max;
	return v;
}
static double chart_point_x(double pad, double w, int n, int i) {
	return pad + w * (double)i / (double)(n - 1);
}
static double chart_point_y(double pad, double h, const double *vals, int i, double max) {
	return pad + h * (1.0 - chart_clamp(vals[i], max) / max);
}
static void chart_smooth_path(cairo_t *cr, double pad, double w, double h,
		const double *vals, int n, double max) {
	double x0 = chart_point_x(pad, w, n, 0);
	double y0 = chart_point_y(pad, h, vals, 0, max);
	cairo_move_to(cr, x0, y0);
	for (int i = 0; i < n - 1; i++) {
		int i0 = i - 1 < 0 ? 0 : i - 1;
		int i3 = i + 2 >= n ? n - 1 : i + 2;
		double x1 = chart_point_x(pad, w, n, i);
		double y1 = chart_point_y(pad, h, vals, i, max);
		double x2 = chart_point_x(pad, w, n, i + 1);
		double y2 = chart_point_y(pad, h, vals, i + 1, max);
		double xa = chart_point_x(pad, w, n, i0);
		double ya = chart_point_y(pad, h, vals, i0, max);
		double xb = chart_point_x(pad, w, n, i3);
		double yb = chart_point_y(pad, h, vals, i3, max);
		cairo_curve_to(cr, x1 + (x2 - xa) / 6.0, y1 + (y2 - ya) / 6.0,
			x2 - (xb - x1) / 6.0, y2 - (yb - y1) / 6.0, x2, y2);
	}
}
static void chart_series(cairo_t *cr, double pad, double w, double h, const double *vals, int n,
		double max, double r, double g, double b, int filled) {
	if (vals == NULL || n <= 0 || max <= 0) return;
	if (n == 1) {
		double y = chart_point_y(pad, h, vals, 0, max);
		cairo_set_source_rgba(cr, r, g, b, 1.0);
		cairo_arc(cr, pad + w / 2.0, y, 4.0, 0, 6.283185307179586);
		cairo_fill(cr);
		return;
	}
	if (filled) {
		cairo_move_to(cr, pad, pad + h);
		cairo_line_to(cr, chart_point_x(pad, w, n, 0), chart_point_y(pad, h, vals, 0, max));
		chart_smooth_path(cr, pad, w, h, vals, n, max);
		cairo_line_to(cr, pad + w, pad + h);
		cairo_close_path(cr);
		cairo_set_source_rgba(cr, r, g, b, 0.16);
		cairo_fill(cr);
	}
	chart_smooth_path(cr, pad, w, h, vals, n, max);
	cairo_set_source_rgba(cr, r, g, b, 1.0);
	cairo_set_line_width(cr, 2.4);
	cairo_set_line_join(cr, CAIRO_LINE_JOIN_ROUND);
	cairo_set_line_cap(cr, CAIRO_LINE_CAP_ROUND);
	cairo_stroke(cr);
	double lx = chart_point_x(pad, w, n, n - 1);
	double ly = chart_point_y(pad, h, vals, n - 1, max);
	cairo_arc(cr, lx, ly, 3.8, 0, 6.283185307179586);
	cairo_fill(cr);
}
static void draw_chart(cairo_t *cr, int width, int height,
		const double *rx, int nrx, const double *tx, int ntx, double max,
		double rxr, double rxg, double rxb, double txr, double txg, double txb,
		double gr, double gg, double gb, int filled) {
	double pad = 14.0;
	double w = width - 2.0 * pad;
	double h = height - 2.0 * pad;
	if (w <= 0 || h <= 0) return;
	cairo_set_line_width(cr, 1.0);
	cairo_set_source_rgba(cr, gr, gg, gb, 0.40);
	for (int i = 1; i < 4; i++) {
		double y = pad + h * (double)i / 4.0;
		cairo_move_to(cr, pad, y);
		cairo_line_to(cr, pad + w, y);
	}
	cairo_stroke(cr);
	cairo_set_source_rgba(cr, gr, gg, gb, 0.70);
	cairo_move_to(cr, pad, pad + h);
	cairo_line_to(cr, pad + w, pad + h);
	cairo_stroke(cr);
	chart_series(cr, pad, w, h, tx, ntx, max, txr, txg, txb, filled);
	chart_series(cr, pad, w, h, rx, nrx, max, rxr, rxg, rxb, filled);
}
static int system_prefers_dark(void) {
	gboolean dark = FALSE;
	char *theme = NULL;
	g_object_get(gtk_settings_get_default(),
		"gtk-application-prefer-dark-theme", &dark, "gtk-theme-name", &theme, NULL);
	if (theme != NULL) {
		char *lower = g_ascii_strdown(theme, -1);
		dark = dark || g_str_has_suffix(lower, "dark");
		g_free(lower);
		g_free(theme);
	}
	return dark;
}
static void set_prefer_dark(gboolean dark) {
	g_object_set(gtk_settings_get_default(), "gtk-application-prefer-dark-theme", dark, NULL);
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
	"strconv"
	"strings"
	"sync"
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

var (
	idleMu  sync.Mutex
	idleFns = make(map[uint32]func())
	idleSeq uint32
)

//export goIdle
func goIdle(data unsafe.Pointer) C.gboolean {
	id := uint32(uintptr(data))
	idleMu.Lock()
	fn := idleFns[id]
	delete(idleFns, id)
	idleMu.Unlock()
	if fn != nil {
		fn()
	}
	return C.FALSE
}

// IdleAdd schedules f to run once on the GTK main loop. Unlike the other
// callbacks it is safe to call from a background goroutine.
func IdleAdd(f func()) {
	if f == nil {
		return
	}
	idleMu.Lock()
	idleSeq++
	if idleSeq == 0 {
		idleSeq++
	}
	id := idleSeq
	idleFns[id] = f
	idleMu.Unlock()
	C.add_idle(C.guint(id))
}

// chartStates holds the data of every chart widget, keyed by its pointer.
var chartStates = make(map[unsafe.Pointer]*chartState)

// dotStates and donutStates follow the same pattern for the circular widgets.
var (
	dotStates   = make(map[unsafe.Pointer]*dotState)
	donutStates = make(map[unsafe.Pointer]*donutState)
)

//export goDrawDot
func goDrawDot(data unsafe.Pointer, cr *C.cairo_t, width, height C.int) {
	st := dotStates[data]
	if st == nil {
		return
	}
	C.draw_dot(cr, width, height, C.double(st.color[0]), C.double(st.color[1]), C.double(st.color[2]))
}

//export goDrawDonut
func goDrawDonut(data unsafe.Pointer, cr *C.cairo_t, width, height C.int) {
	st := donutStates[data]
	if st == nil {
		return
	}
	var vals *C.double
	if len(st.slices) > 0 {
		vals = (*C.double)(unsafe.Pointer(&st.slices[0]))
	}
	var colors *C.double
	if len(st.slices) > 0 && len(st.colorsFlat) >= len(st.slices)*3 {
		colors = (*C.double)(unsafe.Pointer(&st.colorsFlat[0]))
	}
	center := C.CString(st.center)
	defer C.free(unsafe.Pointer(center))
	C.draw_donut(cr, width, height, vals, C.int(len(st.slices)), colors,
		C.double(st.trackColor[0]), C.double(st.trackColor[1]), C.double(st.trackColor[2]),
		C.double(st.textColor[0]), C.double(st.textColor[1]), C.double(st.textColor[2]),
		center)
}

//export goDrawChart
func goDrawChart(data unsafe.Pointer, cr *C.cairo_t, width, height C.int) {
	st := chartStates[data]
	if st == nil {
		return
	}
	var first, second *C.double
	if len(st.first) > 0 {
		first = (*C.double)(unsafe.Pointer(&st.first[0]))
	}
	if len(st.second) > 0 {
		second = (*C.double)(unsafe.Pointer(&st.second[0]))
	}
	C.draw_chart(cr, width, height, first, C.int(len(st.first)), second, C.int(len(st.second)),
		C.double(st.max),
		C.double(st.firstColor[0]), C.double(st.firstColor[1]), C.double(st.firstColor[2]),
		C.double(st.secondColor[0]), C.double(st.secondColor[1]), C.double(st.secondColor[2]),
		C.double(st.gridColor[0]), C.double(st.gridColor[1]), C.double(st.gridColor[2]),
		cBool(st.filled))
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

func (w *Widget) SetSensitive(v bool) { C.gtk_widget_set_sensitive(w.c(), cBool(v)) }

func (w *Widget) SetHExpand(v bool) { C.gtk_widget_set_hexpand(w.c(), cBool(v)) }

func (w *Widget) SetVExpand(v bool) { C.gtk_widget_set_vexpand(w.c(), cBool(v)) }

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

// SetTooltipText sets the text shown when the pointer rests over the widget.
func (w *Widget) SetTooltipText(text string) {
	cs := C.CString(text)
	defer C.free(unsafe.Pointer(cs))
	C.gtk_widget_set_tooltip_text(w.c(), cs)
}

// CopyText puts text on the display clipboard (for one-click copy buttons).
func (w *Widget) CopyText(text string) {
	cs := cString(text)
	defer freeString(cs)
	C.set_clipboard_text(w.c(), cs)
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

// SetSizeRequest sets the minimum size; -1 leaves a dimension unset.
func (w *Widget) SetSizeRequest(width, height int) {
	C.gtk_widget_set_size_request(w.c(), C.int(width), C.int(height))
}

// SetHAlignStart keeps the widget at its natural width, on the left.
func (w *Widget) SetHAlignStart() { C.gtk_widget_set_halign(w.c(), C.GTK_ALIGN_START) }

// SystemPrefersDark reports whether the desktop settings ask for a dark theme.
func SystemPrefersDark() bool { return C.system_prefers_dark() != 0 }

// SetPreferDark selects the dark or light variant of the system theme.
func SetPreferDark(dark bool) { C.set_prefer_dark(cBool(dark)) }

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

// SetSelectable allows the user to select and copy the label text.
func (l *Label) SetSelectable(selectable bool) {
	C.label_set_selectable(l.c(), cBool(selectable))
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

// NewButton creates an empty button, filled with SetChild.
func NewButton() *Button {
	return &Button{Widget{p: unsafe.Pointer(C.gtk_button_new())}}
}

// SetChild replaces the content of the button.
func (b *Button) SetChild(child Widgetter) {
	C.gtk_button_set_child((*C.GtkButton)(b.p), child.gtkWidget().c())
}

// ConnectClicked registers f to run when the button is activated.
func (b *Button) ConnectClicked(f func()) {
	clickedHandlers[b.p] = f
	C.connect_clicked(b.p, b.p)
}

// --- DropDown and Entry ----------------------------------------------------

// cStringArray builds a NULL-terminated C array of strings.
func cStringArray(items []string) []*C.char {
	arr := make([]*C.char, len(items)+1)
	for i, s := range items {
		arr[i] = C.CString(s)
	}
	return arr
}

func freeCStringArray(arr []*C.char) {
	for _, p := range arr {
		if p != nil {
			C.free(unsafe.Pointer(p))
		}
	}
}

// DropDown wraps a GtkDropDown holding a list of text items.
type DropDown struct{ Widget }

// NewDropDown creates a dropdown with items; the first one is selected.
func NewDropDown(items []string) *DropDown {
	arr := cStringArray(items)
	defer freeCStringArray(arr)
	return &DropDown{Widget{p: unsafe.Pointer(C.new_drop_down(&arr[0]))}}
}

// Selected returns the selected index, or -1 when nothing is selected.
func (d *DropDown) Selected() int {
	n := C.drop_down_selected(d.c())
	if n == C.GTK_INVALID_LIST_POSITION {
		return -1
	}
	return int(n)
}

// SetSelected selects the item at index i; out-of-range values are ignored.
func (d *DropDown) SetSelected(i int) {
	if i < 0 {
		return
	}
	C.drop_down_select(d.c(), C.guint(i))
}

// Entry wraps a GtkEntry single-line text field.
type Entry struct{ Widget }

// NewEntry creates a text field with initial text.
func NewEntry(text string) *Entry {
	cs := cString(text)
	defer freeString(cs)
	return &Entry{Widget{p: unsafe.Pointer(C.new_entry_widget(cs))}}
}

// SetText replaces the field text.
func (e *Entry) SetText(text string) {
	cs := cString(text)
	defer freeString(cs)
	C.entry_set_text(e.c(), cs)
}

// GetText returns the current field text.
func (e *Entry) GetText() string { return C.GoString(C.entry_get_text(e.c())) }

// SetPlaceholder sets the hint shown while the field is empty.
func (e *Entry) SetPlaceholder(text string) {
	cs := cString(text)
	defer freeString(cs)
	C.entry_set_placeholder(e.c(), cs)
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

// NewLinkButtonWithChild creates a web link whose visible content is a custom
// widget (for example an icon and the network name).
func NewLinkButtonWithChild(uri string, child Widgetter) *LinkButton {
	cu := cString(uri)
	defer freeString(cu)
	link := &LinkButton{Widget{p: unsafe.Pointer(C.gtk_link_button_new(cu))}}
	C.gtk_button_set_child((*C.GtkButton)(link.p), child.gtkWidget().c())
	return link
}

// --- Image ---

// Image wraps a GtkImage.
type Image struct{ Widget }

// NewImageFromIconName shows an icon of the system icon theme.
func NewImageFromIconName(iconName string) *Image {
	cs := cString(iconName)
	defer freeString(cs)
	return &Image{Widget{p: unsafe.Pointer(C.gtk_image_new_from_icon_name(cs))}}
}

// Picture wraps a GtkPicture showing an image file.
type Picture struct{ Widget }

// NewPictureFromFile loads an image file into a square picture of size pixels.
// It returns nil when the file cannot be decoded.
func NewPictureFromFile(path string, size int) *Picture {
	cp := cString(path)
	defer freeString(cp)
	p := C.new_picture_from_file(cp, C.int(size))
	if p == nil {
		return nil
	}
	return &Picture{Widget{p: unsafe.Pointer(p)}}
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

// Remove takes child out of the box; a nil or absent child is ignored.
func (b *Box) Remove(child Widgetter) {
	if child == nil {
		return
	}
	C.gtk_box_remove((*C.GtkBox)(b.p), child.gtkWidget().c())
}

// SetHomogeneous gives every child of the box the same size.
func (b *Box) SetHomogeneous(v bool) { C.gtk_box_set_homogeneous((*C.GtkBox)(b.p), cBool(v)) }

// --- FlowBox ----------------------------------------------------------------

// FlowBox wraps a GtkFlowBox: children flow into as many columns as fit.
type FlowBox struct{ Widget }

func NewFlowBox() *FlowBox {
	return &FlowBox{Widget{p: unsafe.Pointer(C.new_flow_box())}}
}

// Append adds child to the flow box.
func (f *FlowBox) Append(child Widgetter) {
	C.flow_box_append_child(f.c(), child.gtkWidget().c())
}

// Clear removes every child from the flow box.
func (f *FlowBox) Clear() { C.flow_box_clear(f.c()) }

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

// --- Stack ---

// Stack wraps a GtkStack.
type Stack struct{ Widget }

func NewStack() *Stack {
	return &Stack{Widget{p: unsafe.Pointer(C.gtk_stack_new())}}
}

// AddNamed adds a page under name.
func (s *Stack) AddNamed(child Widgetter, name string) {
	cn := cString(name)
	defer freeString(cn)
	C.gtk_stack_add_named((*C.GtkStack)(s.p), child.gtkWidget().c(), cn)
}

// SetVisibleChildName shows the page added under name.
func (s *Stack) SetVisibleChildName(name string) {
	cn := cString(name)
	defer freeString(cn)
	C.gtk_stack_set_visible_child_name((*C.GtkStack)(s.p), cn)
}

// SetCrossfade animates page changes with a short crossfade of ms milliseconds.
func (s *Stack) SetCrossfade(ms int) {
	C.stack_set_crossfade(unsafe.Pointer(s.p), C.guint(ms))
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

// IsMinimized reports whether the window manager currently marks the window
// as minimized. It is false before the window has a surface or when the
// display server does not expose the minimized state.
func (w *ApplicationWindow) IsMinimized() bool {
	return C.window_is_minimized((*C.GtkWindow)(w.p)) != 0
}

// ConnectCloseRequest registers f to run when the window is asked to close.
// Returning true from f cancels the close; false lets it proceed.
func (w *ApplicationWindow) ConnectCloseRequest(f func() bool) {
	closeHandlers[w.p] = f
	C.connect_close_request(w.p, w.p)
}

// --- Chart -----------------------------------------------------------------

// chartState is the data and palette of one Chart widget.
type chartState struct {
	first, second           []float64
	max                     float64
	firstColor, secondColor [3]float64
	gridColor               [3]float64
	filled                  bool
}

// Chart wraps a GtkDrawingArea that draws one or two series with Cairo.
// Series values are scaled to max; a nil second series draws only the first.
type Chart struct {
	Widget
	state *chartState
}

// NewChart creates a chart of the given height. filled selects the translucent
// area under the lines; false draws only the lines (sparkline style).
func NewChart(height int, filled bool) *Chart {
	w := C.new_chart_widget(C.int(height))
	ptr := unsafe.Pointer(w)
	st := &chartState{
		firstColor:  [3]float64{0.23, 0.51, 0.96},
		secondColor: [3]float64{0.85, 0.55, 0.1},
		gridColor:   [3]float64{0.55, 0.6, 0.68},
		max:         1,
		filled:      filled,
	}
	chartStates[ptr] = st
	C.set_chart_draw_data(w, ptr)
	return &Chart{Widget: Widget{p: ptr}, state: st}
}

// SetSeries replaces the chart data and requests a redraw.
func (c *Chart) SetSeries(first, second []float64, max float64) {
	c.state.first = append([]float64(nil), first...)
	c.state.second = append([]float64(nil), second...)
	if !(max > 0) {
		max = 1
	}
	c.state.max = max
	C.queue_redraw_widget(c.c())
}

// SetColors changes the line colours and grid colour from "#rrggbb" strings.
func (c *Chart) SetColors(firstHex, secondHex, gridHex string) {
	c.state.firstColor = parseHexColor(firstHex)
	c.state.secondColor = parseHexColor(secondHex)
	c.state.gridColor = parseHexColor(gridHex)
	C.queue_redraw_widget(c.c())
}

// --- ColorDot --------------------------------------------------------------

type dotState struct {
	color [3]float64
}

// ColorDot is a Cairo-drawn circle of a solid colour. Unlike a CSS-rounded
// label it is always a perfect circle at any font or GTK theme scale.
type ColorDot struct {
	Widget
	state *dotState
}

// NewColorDot creates a dot of size pixels showing hex ("#rrggbb").
func NewColorDot(hex string, size int) *ColorDot {
	w := C.new_square_widget(C.int(size))
	ptr := unsafe.Pointer(w)
	st := &dotState{color: parseHexColor(hex)}
	dotStates[ptr] = st
	C.set_dot_draw_data(w, ptr)
	return &ColorDot{Widget: Widget{p: ptr}, state: st}
}

// SetColor changes the fill colour and requests a redraw.
func (d *ColorDot) SetColor(hex string) {
	d.state.color = parseHexColor(hex)
	C.queue_redraw_widget(d.c())
}

// --- DonutChart ------------------------------------------------------------

type donutState struct {
	slices     []float64
	palette    []string
	colorsFlat []float64
	textColor  [3]float64
	trackColor [3]float64
	center     string
}

// rebuildColors expands palette over the current slices so SetSlices and
// SetColors can be called in any order.
func (st *donutState) rebuildColors() {
	n := len(st.slices)
	if n == 0 || len(st.palette) == 0 {
		st.colorsFlat = nil
		return
	}
	flat := make([]float64, 0, n*3)
	for i := 0; i < n; i++ {
		c := parseHexColor(st.palette[i%len(st.palette)])
		flat = append(flat, c[0], c[1], c[2])
	}
	st.colorsFlat = flat
}

// DonutChart wraps a GtkDrawingArea that draws proportional slices as a ring,
// with an optional short text in the centre.
type DonutChart struct {
	Widget
	state *donutState
}

// NewDonutChart creates a square donut chart of size pixels.
func NewDonutChart(size int) *DonutChart {
	w := C.new_square_widget(C.int(size))
	ptr := unsafe.Pointer(w)
	st := &donutState{
		textColor:  [3]float64{0.2, 0.25, 0.33},
		trackColor: [3]float64{0.85, 0.88, 0.92},
	}
	donutStates[ptr] = st
	C.set_donut_draw_data(w, ptr)
	return &DonutChart{Widget: Widget{p: ptr}, state: st}
}

// SetSlices replaces the slice values and the short centre text.
func (d *DonutChart) SetSlices(values []float64, center string) {
	d.state.slices = append([]float64(nil), values...)
	d.state.center = center
	d.state.rebuildColors()
	C.queue_redraw_widget(d.c())
}

// SetColors sets the slice palette (cycled when shorter than the slices), the
// centre text colour and the background ring colour from "#rrggbb" strings.
func (d *DonutChart) SetColors(colors []string, textHex, trackHex string) {
	d.state.palette = append([]string(nil), colors...)
	d.state.textColor = parseHexColor(textHex)
	d.state.trackColor = parseHexColor(trackHex)
	d.state.rebuildColors()
	C.queue_redraw_widget(d.c())
}

// parseHexColor turns "#rrggbb" into normalised RGB channels.
func parseHexColor(s string) [3]float64 {
	s = strings.TrimPrefix(s, "#")
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil || len(s) != 6 {
		return [3]float64{0.5, 0.5, 0.5}
	}
	return [3]float64{
		float64((v>>16)&0xff) / 255,
		float64((v>>8)&0xff) / 255,
		float64(v&0xff) / 255,
	}
}
