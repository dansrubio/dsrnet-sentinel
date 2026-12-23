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
extern gboolean goFrame(void *data);
extern void goDrawChart(void *data, cairo_t *cr, int width, int height);
extern void goDrawDot(void *data, cairo_t *cr, int width, int height);
extern void goDrawDonut(void *data, cairo_t *cr, int width, int height);
extern void goChartMotion(void *data, double x, double y, int width, int height);
extern void goChartLeave(void *data);
extern void goChartClick(void *data, double x, double y);
extern void goDonutMotion(void *data, double x, double y, int width, int height);
extern void goDonutLeave(void *data);
extern void goEntryChanged(void *data);

static void activate_cb(GtkApplication *app, void *data) { goActivate(data); }
static void clicked_cb(GtkButton *btn, void *data) { goButtonClicked(data); }
static void toggled_cb(GtkCheckButton *btn, void *data) { goCheckToggled(data); }
static gboolean close_cb(GtkWindow *win, void *data) { return goCloseRequest(data); }
static gboolean tick_cb(void *data) { return goTick(data); }
static gboolean idle_cb(void *data) { return goIdle(data); }
static guint add_idle(guint id) { return g_idle_add(idle_cb, GUINT_TO_POINTER(id)); }
static gboolean frame_cb(void *data) { return goFrame(data); }
static guint add_frame(guint id) { return g_timeout_add(16, frame_cb, GUINT_TO_POINTER(id)); }
static void chart_draw_cb(GtkDrawingArea *area, cairo_t *cr, int width, int height, gpointer data) {
	goDrawChart(data, cr, width, height);
}
static void dot_draw_cb(GtkDrawingArea *area, cairo_t *cr, int width, int height, gpointer data) {
	goDrawDot(data, cr, width, height);
}
static void donut_draw_cb(GtkDrawingArea *area, cairo_t *cr, int width, int height, gpointer data) {
	goDrawDonut(data, cr, width, height);
}
static void chart_motion_cb(GtkEventControllerMotion *c, double x, double y, void *data) {
	GtkWidget *w = gtk_event_controller_get_widget(GTK_EVENT_CONTROLLER(c));
	goChartMotion(data, x, y, w != NULL ? gtk_widget_get_width(w) : 0,
		w != NULL ? gtk_widget_get_height(w) : 0);
}
static void chart_leave_cb(GtkEventControllerMotion *c, void *data) {
	(void)c;
	goChartLeave(data);
}
static void chart_click_cb(GtkGestureClick *g, int n_press, double x, double y, void *data) {
	(void)g;
	if (n_press == 1) goChartClick(data, x, y);
}
static void donut_motion_cb(GtkEventControllerMotion *c, double x, double y, void *data) {
	GtkWidget *w = gtk_event_controller_get_widget(GTK_EVENT_CONTROLLER(c));
	goDonutMotion(data, x, y, w != NULL ? gtk_widget_get_width(w) : 0,
		w != NULL ? gtk_widget_get_height(w) : 0);
}
static void donut_leave_cb(GtkEventControllerMotion *c, void *data) {
	(void)c;
	goDonutLeave(data);
}
static void entry_changed_cb(GtkEditable *e, void *data) {
	(void)e;
	goEntryChanged(data);
}
static void connect_entry_changed(void *w, void *data) {
	g_signal_connect(w, "changed", G_CALLBACK(entry_changed_cb), data);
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
	GtkEventController *motion = gtk_event_controller_motion_new();
	gtk_widget_add_controller(w, motion);
	g_signal_connect(motion, "motion", G_CALLBACK(donut_motion_cb), data);
	g_signal_connect(motion, "leave", G_CALLBACK(donut_leave_cb), data);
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
		double ar, double ag, double ab, const char *center,
		int hover, const char *hover_center) {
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
			double lw = i == hover ? thickness * 1.22 : thickness;
			cairo_set_line_width(cr, lw);
			cairo_set_source_rgba(cr, colors[i*3], colors[i*3+1], colors[i*3+2], i == hover ? 1.0 : 0.92);
			cairo_set_line_cap(cr, CAIRO_LINE_CAP_BUTT);
			cairo_arc(cr, cx, cy, mid, start + g, start + sweep - g);
			cairo_stroke(cr);
			start += sweep;
		}
	}
	const char *label = center;
	if (hover >= 0 && hover < n && hover_center != NULL && hover_center[0] != '\0') {
		label = hover_center;
	}
	if (label != NULL && label[0] != '\0') {
		cairo_select_font_face(cr, "Sans", CAIRO_FONT_SLANT_NORMAL, CAIRO_FONT_WEIGHT_BOLD);
		double fs = radius * 0.33;
		if (fs < 10.0) fs = 10.0;
		cairo_set_font_size(cr, fs);
		cairo_text_extents_t ext;
		cairo_text_extents(cr, label, &ext);
		double maxw = 2.0 * (radius - thickness) - 6.0;
		if (maxw > 0 && ext.width > maxw) {
			fs = fs * maxw / ext.width;
			if (fs < 8.0) fs = 8.0;
			cairo_set_font_size(cr, fs);
			cairo_text_extents(cr, label, &ext);
		}
		cairo_set_source_rgba(cr, ar, ag, ab, 1.0);
		double tx = cx - ext.width / 2.0 - ext.x_bearing;
		double ty = cy - ext.height / 2.0 - ext.y_bearing;
		cairo_move_to(cr, tx, ty);
		cairo_show_text(cr, label);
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
	GtkEventController *motion = gtk_event_controller_motion_new();
	gtk_widget_add_controller(w, motion);
	g_signal_connect(motion, "motion", G_CALLBACK(chart_motion_cb), data);
	g_signal_connect(motion, "leave", G_CALLBACK(chart_leave_cb), data);
	GtkGesture *click = gtk_gesture_click_new();
	gtk_gesture_single_set_button(GTK_GESTURE_SINGLE(click), 1);
	gtk_widget_add_controller(w, GTK_EVENT_CONTROLLER(click));
	g_signal_connect(click, "pressed", G_CALLBACK(chart_click_cb), data);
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
		const double *vals, int n, double max, int move) {
	double x0 = chart_point_x(pad, w, n, 0);
	double y0 = chart_point_y(pad, h, vals, 0, max);
	if (move) cairo_move_to(cr, x0, y0);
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
	cairo_save(cr);
	cairo_rectangle(cr, pad, pad, w, h);
	cairo_clip(cr);
	if (filled) {
		cairo_new_path(cr);
		cairo_move_to(cr, pad, pad + h);
		cairo_line_to(cr, chart_point_x(pad, w, n, 0), chart_point_y(pad, h, vals, 0, max));
		chart_smooth_path(cr, pad, w, h, vals, n, max, 0);
		cairo_line_to(cr, pad + w, pad + h);
		cairo_close_path(cr);
		cairo_set_source_rgba(cr, r, g, b, 0.16);
		cairo_fill(cr);
	}
	cairo_new_path(cr);
	chart_smooth_path(cr, pad, w, h, vals, n, max, 1);
	cairo_set_source_rgba(cr, r, g, b, 1.0);
	cairo_set_line_width(cr, 2.4);
	cairo_set_line_join(cr, CAIRO_LINE_JOIN_ROUND);
	cairo_set_line_cap(cr, CAIRO_LINE_CAP_ROUND);
	cairo_stroke(cr);
	double lx = chart_point_x(pad, w, n, n - 1);
	double ly = chart_point_y(pad, h, vals, n - 1, max);
	cairo_arc(cr, lx, ly, 3.8, 0, 6.283185307179586);
	cairo_fill(cr);
	cairo_restore(cr);
}
static void chart_round_rect(cairo_t *cr, double x, double y, double w, double h, double r) {
	if (r > w / 2.0) r = w / 2.0;
	if (r > h / 2.0) r = h / 2.0;
	cairo_new_sub_path(cr);
	cairo_arc(cr, x + w - r, y + r, r, -1.5707963267948966, 0);
	cairo_arc(cr, x + w - r, y + h - r, r, 0, 1.5707963267948966);
	cairo_arc(cr, x + r, y + h - r, r, 1.5707963267948966, 3.141592653589793);
	cairo_arc(cr, x + r, y + r, r, 3.141592653589793, 4.71238898038469);
	cairo_close_path(cr);
}
static void chart_callout(cairo_t *cr, double x, double y, double maxW,
		const char *line1, const char *line2,
		double tr, double tg, double tb, double br, double bg, double bb,
		double gr, double gg, double gb) {
	cairo_select_font_face(cr, "Sans", CAIRO_FONT_SLANT_NORMAL, CAIRO_FONT_WEIGHT_NORMAL);
	cairo_set_font_size(cr, 11.0);
	cairo_text_extents_t e1, e2;
	double w1 = 0.0, w2 = 0.0, h1 = 0.0, h2 = 0.0;
	if (line1 != NULL && line1[0] != '\0') {
		cairo_text_extents(cr, line1, &e1);
		w1 = e1.width; h1 = e1.height;
	}
	if (line2 != NULL && line2[0] != '\0') {
		cairo_text_extents(cr, line2, &e2);
		w2 = e2.width; h2 = e2.height;
	}
	if (w1 == 0.0 && w2 == 0.0) return;
	double boxW = (w1 > w2 ? w1 : w2) + 20.0;
	double boxH = 14.0 + (h1 > 0 ? h1 + 3.0 : 0) + (h2 > 0 ? h2 : 0);
	if (boxW > maxW) boxW = maxW;
	if (x < 4.0) x = 4.0;
	if (x + boxW > maxW + 4.0) x = maxW + 4.0 - boxW;
	if (y < 2.0) y = 2.0;
	chart_round_rect(cr, x, y, boxW, boxH, 7.0);
	cairo_set_source_rgba(cr, br, bg, bb, 0.95);
	cairo_fill_preserve(cr);
	cairo_set_source_rgba(cr, gr, gg, gb, 0.6);
	cairo_set_line_width(cr, 1.0);
	cairo_stroke(cr);
	cairo_set_source_rgba(cr, tr, tg, tb, 1.0);
	double ty = y + 7.0;
	if (h1 > 0) {
		ty += e1.height;
		cairo_move_to(cr, x + 10.0, ty - 1.0);
		cairo_show_text(cr, line1);
		ty += 3.0;
	}
	if (h2 > 0) {
		ty += e2.height;
		cairo_move_to(cr, x + 10.0, ty - 1.0);
		cairo_show_text(cr, line2);
	}
	cairo_new_path(cr);
}
static void draw_chart(cairo_t *cr, int width, int height,
		const double *rx, int nrx, const double *tx, int ntx, double max,
		double rxr, double rxg, double rxb, double txr, double txg, double txb,
		double gr, double gg, double gb, int filled,
		int hover, const char *line1, const char *line2,
		double tr, double tg, double tb, double br, double bg, double bb) {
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
	if (hover >= 0 && nrx > 0) {
		if (hover >= nrx) hover = nrx - 1;
		double hx = nrx > 1 ? chart_point_x(pad, w, nrx, hover) : pad + w / 2.0;
		double dash[] = {4.0, 4.0};
		cairo_set_dash(cr, dash, 2, 0.0);
		cairo_set_source_rgba(cr, gr, gg, gb, 0.65);
		cairo_set_line_width(cr, 1.0);
		cairo_move_to(cr, hx, pad);
		cairo_line_to(cr, hx, pad + h);
		cairo_stroke(cr);
		cairo_set_dash(cr, NULL, 0, 0.0);
		if (hover < nrx) {
			double hy = chart_point_y(pad, h, rx, hover, max);
			cairo_set_source_rgba(cr, rxr, rxg, rxb, 1.0);
			cairo_arc(cr, hx, hy, 5.0, 0, 6.283185307179586);
			cairo_fill(cr);
			cairo_set_source_rgba(cr, br, bg, bb, 1.0);
			cairo_arc(cr, hx, hy, 2.2, 0, 6.283185307179586);
			cairo_fill(cr);
		}
		if (hover < ntx) {
			double hy = chart_point_y(pad, h, tx, hover, max);
			cairo_set_source_rgba(cr, txr, txg, txb, 1.0);
			cairo_arc(cr, hx, hy, 5.0, 0, 6.283185307179586);
			cairo_fill(cr);
			cairo_set_source_rgba(cr, br, bg, bb, 1.0);
			cairo_arc(cr, hx, hy, 2.2, 0, 6.283185307179586);
			cairo_fill(cr);
		}
		double bx = hx + 14.0;
		if (bx + 220.0 > pad + w) bx = hx - 234.0;
		chart_callout(cr, bx, pad + 6.0, pad + w, line1, line2,
			tr, tg, tb, br, bg, bb, gr, gg, gb);
	}
}
static int system_prefers_dark(void) {
	GSettingsSchemaSource *src = g_settings_schema_source_get_default();
	if (src != NULL) {
		GSettingsSchema *schema = g_settings_schema_source_lookup(src, "org.gnome.desktop.interface", TRUE);
		if (schema != NULL) {
			if (g_settings_schema_has_key(schema, "color-scheme")) {
				GSettings *settings = g_settings_new("org.gnome.desktop.interface");
				char *scheme = g_settings_get_string(settings, "color-scheme");
				int result = -1;
				if (g_strcmp0(scheme, "prefer-dark") == 0) result = 1;
				else if (g_strcmp0(scheme, "prefer-light") == 0) result = 0;
				g_free(scheme);
				g_object_unref(settings);
				if (result >= 0) {
					g_settings_schema_unref(schema);
					return result;
				}
			}
			g_settings_schema_unref(schema);
		}
	}
	char *theme = NULL;
	g_object_get(gtk_settings_get_default(), "gtk-theme-name", &theme, NULL);
	int result = 0;
	if (theme != NULL) {
		char *lower = g_ascii_strdown(theme, -1);
		result = strstr(lower, "dark") != NULL;
		g_free(lower);
		g_free(theme);
	}
	return result;
}
typedef struct {
	guchar *pixels;
	int tex_w;
	int tex_h;
	double angle;
	double bg[3];
	double accent[3];
	double text[3];
} AvatarData;

static void avatar_data_free(gpointer data) {
	AvatarData *d = (AvatarData *)data;
	if (d == NULL) return;
	g_free(d->pixels);
	g_free(d);
}

static void avatar_round_path(cairo_t *cr, double x, double y, double w, double h, double r) {
	if (r > w / 2.0) r = w / 2.0;
	if (r > h / 2.0) r = h / 2.0;
	cairo_new_sub_path(cr);
	cairo_arc(cr, x + w - r, y + r, r, -1.5707963267948966, 0);
	cairo_arc(cr, x + w - r, y + h - r, r, 0, 1.5707963267948966);
	cairo_arc(cr, x + r, y + h - r, r, 1.5707963267948966, 3.141592653589793);
	cairo_arc(cr, x + r, y + r, r, 3.141592653589793, 4.71238898038469);
	cairo_close_path(cr);
}

static void avatar_draw_cb(GtkDrawingArea *area, cairo_t *cr, int width, int height, gpointer data) {
	(void)area;
	AvatarData *d = (AvatarData *)data;
	if (d == NULL) return;
	double side = width < height ? width : height;
	if (side <= 4.0) return;
	double r = side / 2.0 - 1.0;
	double cx = width / 2.0;
	double cy = height / 2.0;
	cairo_save(cr);
	avatar_round_path(cr, cx - r, cy - r, r * 2.0, r * 2.0, r * 0.42);
	cairo_clip(cr);
	cairo_set_source_rgba(cr, d->bg[0], d->bg[1], d->bg[2], 1.0);
	cairo_paint(cr);
	if (d->pixels != NULL && d->tex_w > 0 && d->tex_h > 0) {
		int tw = d->tex_w;
		int th = d->tex_h;
		double scale = (double)side / (double)(tw < th ? tw : th);
		double dw = tw * scale;
		double dh = th * scale;
		cairo_surface_t *surface = cairo_image_surface_create_for_data(
			d->pixels, CAIRO_FORMAT_ARGB32, tw, th, tw * 4);
		cairo_save(cr);
		cairo_translate(cr, cx, cy);
		cairo_rotate(cr, d->angle * 3.141592653589793 / 180.0);
		cairo_translate(cr, -dw / 2.0, -dh / 2.0);
		cairo_scale(cr, scale, scale);
		cairo_set_source_surface(cr, surface, 0, 0);
		cairo_rectangle(cr, 0, 0, tw, th);
		cairo_fill(cr);
		cairo_restore(cr);
		cairo_surface_destroy(surface);
	} else {
		cairo_set_source_rgba(cr, d->accent[0], d->accent[1], d->accent[2], 0.85);
		cairo_arc(cr, cx, cy - r * 0.20, r * 0.25, 0, 6.283185307179586);
		cairo_fill(cr);
		cairo_arc(cr, cx, cy + r * 0.92, r * 0.57, 3.141592653589793, 6.283185307179586);
		cairo_fill(cr);
	}
	cairo_restore(cr);
	cairo_save(cr);
	avatar_round_path(cr, cx - r, cy - r, r * 2.0, r * 2.0, r * 0.42);
	cairo_set_source_rgba(cr, d->accent[0], d->accent[1], d->accent[2], 0.75);
	cairo_set_line_width(cr, 2.0);
	cairo_stroke(cr);
	cairo_restore(cr);
}

static GtkWidget *new_avatar_widget(int size) {
	GtkWidget *w = gtk_drawing_area_new();
	gtk_widget_set_halign(w, GTK_ALIGN_START);
	gtk_widget_set_valign(w, GTK_ALIGN_START);
	gtk_widget_set_size_request(w, size, size);
	gtk_widget_set_hexpand(w, FALSE);
	gtk_widget_set_vexpand(w, FALSE);
	gtk_widget_set_overflow(w, GTK_OVERFLOW_HIDDEN);
	AvatarData *d = g_new0(AvatarData, 1);
	d->bg[0] = 0.12; d->bg[1] = 0.16; d->bg[2] = 0.22;
	d->accent[0] = 0.23; d->accent[1] = 0.51; d->accent[2] = 0.96;
	d->text[0] = 0.9; d->text[1] = 0.92; d->text[2] = 0.96;
	gtk_drawing_area_set_draw_func(GTK_DRAWING_AREA(w), avatar_draw_cb, d, NULL);
	g_object_set_data_full(G_OBJECT(w), "avatar-data", d, avatar_data_free);
	return w;
}

static int avatar_set_file(void *w, const char *path) {
	AvatarData *d = g_object_get_data(G_OBJECT(w), "avatar-data");
	if (d == NULL || path == NULL || path[0] == '\0') return 0;
	GError *err = NULL;
	GFile *file = g_file_new_for_path(path);
	GdkTexture *texture = gdk_texture_new_from_file(file, &err);
	g_object_unref(file);
	if (texture == NULL) {
		if (err != NULL) g_error_free(err);
		return 0;
	}
	int tw = gdk_texture_get_width(texture);
	int th = gdk_texture_get_height(texture);
	if (tw <= 0 || th <= 0) {
		g_object_unref(texture);
		return 0;
	}
	guchar *pixels = g_try_malloc_n((gsize)tw * (gsize)th, 4);
	if (pixels == NULL) {
		g_object_unref(texture);
		return 0;
	}
	gdk_texture_download(texture, pixels, (gsize)tw * 4);
	g_object_unref(texture);
	g_free(d->pixels);
	d->pixels = pixels;
	d->tex_w = tw;
	d->tex_h = th;
	gtk_widget_queue_draw((GtkWidget *)w);
	return 1;
}

static void avatar_set_angle(void *w, double angle) {
	AvatarData *d = g_object_get_data(G_OBJECT(w), "avatar-data");
	if (d == NULL) return;
	d->angle = angle;
	gtk_widget_queue_draw((GtkWidget *)w);
}

static void avatar_set_colors(void *w, double br, double bg, double bb,
		double ar, double ag, double ab, double tr, double tg, double tb) {
	AvatarData *d = g_object_get_data(G_OBJECT(w), "avatar-data");
	if (d == NULL) return;
	d->bg[0] = br; d->bg[1] = bg; d->bg[2] = bb;
	d->accent[0] = ar; d->accent[1] = ag; d->accent[2] = ab;
	d->text[0] = tr; d->text[1] = tg; d->text[2] = tb;
	gtk_widget_queue_draw((GtkWidget *)w);
}

typedef struct {
	char *kind;
	double accent[3];
	double text[3];
	double surface[3];
	double bg[3];
	guchar *pixels;
	int tex_w;
	int tex_h;
} MotifData;

static void motif_data_free(gpointer data) {
	MotifData *d = (MotifData *)data;
	if (d == NULL) return;
	g_free(d->kind);
	g_free(d->pixels);
	g_free(d);
}

static void motif_line(cairo_t *cr, double x1, double y1, double x2, double y2) {
	cairo_move_to(cr, x1, y1);
	cairo_line_to(cr, x2, y2);
	cairo_stroke(cr);
}

static void motif_draw_cover(cairo_t *cr, MotifData *d, int width, int height, double alpha) {
	if (d == NULL || d->pixels == NULL || d->tex_w <= 0 || d->tex_h <= 0) return;
	double sx = (double)width / (double)d->tex_w;
	double sy = (double)height / (double)d->tex_h;
	double scale = sx > sy ? sx : sy;
	double dw = d->tex_w * scale;
	double dh = d->tex_h * scale;
	double ox = (width - dw) / 2.0;
	double oy = (height - dh) / 2.0;
	cairo_surface_t *surface = cairo_image_surface_create_for_data(
		d->pixels, CAIRO_FORMAT_ARGB32, d->tex_w, d->tex_h, d->tex_w * 4);
	cairo_save(cr);
	cairo_translate(cr, ox, oy);
	cairo_scale(cr, scale, scale);
	cairo_rectangle(cr, 0, 0, d->tex_w, d->tex_h);
	cairo_clip(cr);
	cairo_set_source_surface(cr, surface, 0, 0);
	cairo_paint_with_alpha(cr, alpha);
	cairo_restore(cr);
	cairo_surface_destroy(surface);
}

static void motif_draw_cb(GtkDrawingArea *area, cairo_t *cr, int width, int height, gpointer data) {
	(void)area;
	MotifData *d = (MotifData *)data;
	if (d == NULL || width < 20 || height < 20) return;
	const char *kind = d->kind != NULL ? d->kind : "";
	double pad = 2.0;
	avatar_round_path(cr, pad, pad, width - 2 * pad, height - 2 * pad, 13.0);
	cairo_clip_preserve(cr);
	cairo_set_source_rgba(cr, d->surface[0], d->surface[1], d->surface[2], 1.0);
	cairo_fill_preserve(cr);
	cairo_set_source_rgba(cr, d->accent[0], d->accent[1], d->accent[2], 0.45);
	cairo_set_line_width(cr, 1.5);
	cairo_stroke(cr);
	cairo_save(cr);
	avatar_round_path(cr, pad, pad, width - 2 * pad, height - 2 * pad, 13.0);
	cairo_clip(cr);
	if (d->pixels != NULL && d->tex_w > 0 && d->tex_h > 0) {
		motif_draw_cover(cr, d, width, height, 0.92);
		cairo_pattern_t *veil = cairo_pattern_create_linear(0, 0, 0, height);
		cairo_pattern_add_color_stop_rgba(veil, 0.0, d->bg[0], d->bg[1], d->bg[2], 0.16);
		cairo_pattern_add_color_stop_rgba(veil, 0.55, d->bg[0], d->bg[1], d->bg[2], 0.40);
		cairo_pattern_add_color_stop_rgba(veil, 1.0, d->bg[0], d->bg[1], d->bg[2], 0.88);
		cairo_set_source(cr, veil);
		cairo_paint(cr);
		cairo_pattern_destroy(veil);
		cairo_pattern_t *glow = cairo_pattern_create_linear(0, 0, width, 0);
		cairo_pattern_add_color_stop_rgba(glow, 0.0, d->accent[0], d->accent[1], d->accent[2], 0.30);
		cairo_pattern_add_color_stop_rgba(glow, 0.48, d->accent[0], d->accent[1], d->accent[2], 0.0);
		cairo_pattern_add_color_stop_rgba(glow, 1.0, d->bg[0], d->bg[1], d->bg[2], 0.28);
		cairo_set_source(cr, glow);
		cairo_paint(cr);
		cairo_pattern_destroy(glow);
	}
	double ac[3] = {d->accent[0], d->accent[1], d->accent[2]};
	double tx[3] = {d->text[0], d->text[1], d->text[2]};
	double cx = width * 0.5;
	double cy = height * 0.5;
	if (strcmp(kind, "matrix") == 0) {
		for (int col = 0; col * 22 + 14 < width; col++) {
			double x = 14 + col * 22;
			for (int row = 0; row < height; row += 16) {
				double len = 5 + ((col * 7 + row * 3) % 9);
				double alpha = 0.18 + 0.50 * ((col + row / 16) % 4) / 3.0;
				cairo_set_source_rgba(cr, ac[0], ac[1], ac[2], alpha);
				cairo_rectangle(cr, x, row + 4, 3.0, len);
				cairo_fill(cr);
			}
		}
	} else if (strcmp(kind, "evangelion") == 0) {
		for (int i = 0; i < 5; i++) {
			cairo_set_source_rgba(cr, ac[0], ac[1], ac[2], 0.20 + i * 0.12);
			cairo_set_line_width(cr, 1.5 + i);
			cairo_arc(cr, width * 0.72, cy, 20 + i * 17, 0, 6.283185307179586);
			cairo_stroke(cr);
		}
		cairo_set_source_rgba(cr, tx[0], tx[1], tx[2], 0.55);
		cairo_set_line_width(cr, 1.0);
		for (int i = 0; i < 4; i++) motif_line(cr, 0, 22 + i * 20, width * 0.35, 0);
	} else if (strcmp(kind, "berserk") == 0) {
		for (int i = 0; i < 6; i++) {
			cairo_set_source_rgba(cr, ac[0], ac[1], ac[2], 0.18 + (i % 3) * 0.12);
			cairo_set_line_width(cr, 6.0 - (i % 3) * 2.0);
			motif_line(cr, 8 + i * width / 7.0, height, 50 + i * width / 7.0, 0);
		}
		cairo_set_source_rgba(cr, tx[0], tx[1], tx[2], 0.35);
		cairo_set_line_width(cr, 1.0);
		for (int y = 10; y < height; y += 18) motif_line(cr, width * 0.55, y, width, y + 8);
	} else if (strcmp(kind, "naruto") == 0) {
		cairo_set_line_width(cr, 5.0);
		for (int i = 0; i < 6; i++) {
			cairo_set_source_rgba(cr, ac[0], ac[1], ac[2], 0.22 + 0.09 * (5 - i));
			double rr = 14 + i * 15;
			cairo_arc(cr, width * 0.66, cy, rr, -0.4 + i * 0.25, 4.3 + i * 0.25);
			cairo_stroke(cr);
		}
		cairo_set_source_rgba(cr, tx[0], tx[1], tx[2], 0.25);
		cairo_set_line_width(cr, 1.0);
		for (int i = 0; i < 5; i++) motif_line(cr, 0, cy + i * 12, width * 0.28, cy - 20 + i * 12);
	} else if (strcmp(kind, "onepiece") == 0) {
		cairo_set_source_rgba(cr, ac[0], ac[1], ac[2], 0.75);
		cairo_arc(cr, width * 0.78, height * 0.28, 18, 0, 6.283185307179586);
		cairo_fill(cr);
		cairo_set_line_width(cr, 2.0);
		for (int i = 0; i < 4; i++) {
			cairo_set_source_rgba(cr, ac[0], ac[1], ac[2], 0.55 - i * 0.10);
			double y = height * 0.50 + i * 15;
			cairo_move_to(cr, 0, y);
			for (double x = 0; x <= width; x += 14) {
				cairo_line_to(cr, x, y + 6 * ((int)(x / 28) % 2 == 0 ? -1 : 1));
			}
			cairo_stroke(cr);
		}
		cairo_set_source_rgba(cr, tx[0], tx[1], tx[2], 0.18);
		cairo_set_line_width(cr, 1.0);
		for (int i = 0; i < 3; i++) motif_line(cr, 30 + i * 28, 0, 10 + i * 28, height);
	} else if (strcmp(kind, "cyberpunk") == 0) {
		cairo_set_source_rgba(cr, ac[0], ac[1], ac[2], 0.72);
		cairo_arc(cr, width * 0.78, height * 0.42, 24, 0, 6.283185307179586);
		cairo_fill(cr);
		cairo_set_source_rgba(cr, tx[0], tx[1], tx[2], 0.30);
		cairo_set_line_width(cr, 1.0);
		for (int y = (int)(height * 0.58); y < height; y += 12) motif_line(cr, 0, y, width, y);
		for (int i = -4; i <= 4; i++) motif_line(cr, width * 0.5 + i * 28, height * 0.58, width * 0.5 + i * 90, height);
		motif_line(cr, 0, height * 0.58, width, height * 0.58);
	} else if (strcmp(kind, "vaporwave") == 0) {
		for (int i = 0; i < 6; i++) {
			cairo_set_source_rgba(cr, ac[0], ac[1], ac[2], 0.65 - i * 0.09);
			cairo_rectangle(cr, width * 0.5 - 54, 14 + i * 10, 108, 6);
			cairo_fill(cr);
		}
		cairo_set_source_rgba(cr, tx[0], tx[1], tx[2], 0.28);
		cairo_set_line_width(cr, 1.0);
		for (int i = -5; i <= 5; i++) motif_line(cr, width * 0.5 + i * 22, height * 0.55, width * 0.5 + i * 80, height);
		for (int y = (int)(height * 0.62); y < height; y += 10) motif_line(cr, 0, y, width, y);
	} else if (strcmp(kind, "dragonball") == 0) {
		for (int i = 0; i < 5; i++) {
			double bx = width * (0.12 + i * 0.19);
			double by = cy + (i % 2 == 0 ? -10 : 14);
			double rr = 12 + (i % 2) * 5;
			cairo_set_source_rgba(cr, ac[0], ac[1], ac[2], 0.72);
			cairo_arc(cr, bx, by, rr, 0, 6.283185307179586);
			cairo_fill(cr);
			cairo_set_source_rgba(cr, tx[0], tx[1], tx[2], 0.75);
			cairo_arc(cr, bx, by, 3.0, 0, 6.283185307179586);
			cairo_fill(cr);
		}
	} else if (strcmp(kind, "zelda") == 0) {
		cairo_set_line_width(cr, 2.0);
		cairo_set_source_rgba(cr, ac[0], ac[1], ac[2], 0.70);
		double s = 34.0;
		for (int i = 0; i < 3; i++) {
			double ox = width * 0.5 + (i == 1 ? -s / 2 : (i == 2 ? s / 2 : 0));
			double oy = cy + (i == 0 ? -s / 2 : s / 2) - 4;
			cairo_move_to(cr, ox, oy - s / 2);
			cairo_line_to(cr, ox + s / 2, oy + s / 2);
			cairo_line_to(cr, ox - s / 2, oy + s / 2);
			cairo_close_path(cr);
			cairo_stroke(cr);
		}
		cairo_set_source_rgba(cr, tx[0], tx[1], tx[2], 0.18);
		for (int i = 1; i < 8; i++) motif_line(cr, i * width / 8.0, 0, i * width / 8.0 + 12, height);
	} else if (strcmp(kind, "darksouls") == 0) {
		for (int i = 0; i < 4; i++) {
			cairo_set_source_rgba(cr, ac[0], ac[1], ac[2], 0.34 - i * 0.07);
			cairo_set_line_width(cr, 3.0 - i * 0.5);
			cairo_arc(cr, width * 0.76, cy, 18 + i * 15, 0.4, 5.4);
			cairo_stroke(cr);
		}
		cairo_set_source_rgba(cr, tx[0], tx[1], tx[2], 0.42);
		cairo_set_line_width(cr, 2.0);
		motif_line(cr, width * 0.76, cy + 42, width * 0.76, cy - 48);
		motif_line(cr, width * 0.76 - 13, cy - 30, width * 0.76 + 13, cy - 30);
	} else if (strcmp(kind, "metalgear") == 0) {
		cairo_set_source_rgba(cr, ac[0], ac[1], ac[2], 0.58);
		cairo_set_line_width(cr, 2.0);
		cairo_arc(cr, width * 0.78, cy, 26, 0, 6.283185307179586);
		cairo_stroke(cr);
		motif_line(cr, width * 0.78 - 40, cy, width * 0.78 + 40, cy);
		motif_line(cr, width * 0.78, cy - 40, width * 0.78, cy + 40);
		cairo_set_source_rgba(cr, tx[0], tx[1], tx[2], 0.28);
		cairo_set_line_width(cr, 1.0);
		for (int i = -3; i <= 3; i++) {
			motif_line(cr, width * 0.24 + i * 22, 0, width * 0.24 + i * 22, height);
		}
	} else if (strcmp(kind, "callofduty") == 0) {
		cairo_set_source_rgba(cr, ac[0], ac[1], ac[2], 0.66);
		cairo_set_line_width(cr, 2.0);
		cairo_arc(cr, width * 0.80, cy, 28, 0, 6.283185307179586);
		cairo_stroke(cr);
		motif_line(cr, width * 0.80 - 44, cy, width * 0.80 + 44, cy);
		motif_line(cr, width * 0.80, cy - 44, width * 0.80, cy + 44);
		cairo_set_source_rgba(cr, tx[0], tx[1], tx[2], 0.26);
		cairo_set_line_width(cr, 5.0);
		for (int i = -3; i < 7; i++) motif_line(cr, i * 46, height, i * 46 + 70, height - 80);
	} else if (strcmp(kind, "assassinscreed") == 0) {
		double ox = width * 0.80;
		double oy = cy + 6;
		double sz = 34.0;
		cairo_set_source_rgba(cr, ac[0], ac[1], ac[2], 0.70);
		cairo_set_line_width(cr, 2.5);
		cairo_move_to(cr, ox, oy - sz);
		cairo_line_to(cr, ox + sz, oy + sz);
		cairo_line_to(cr, ox - sz, oy + sz);
		cairo_close_path(cr);
		cairo_stroke(cr);
		cairo_move_to(cr, ox, oy - sz * 0.25);
		cairo_line_to(cr, ox + sz * 0.48, oy + sz * 0.62);
		cairo_line_to(cr, ox - sz * 0.48, oy + sz * 0.62);
		cairo_close_path(cr);
		cairo_stroke(cr);
		cairo_set_source_rgba(cr, tx[0], tx[1], tx[2], 0.35);
		cairo_set_line_width(cr, 1.5);
		cairo_arc(cr, ox, oy, 62, 0.2, 2.95);
		cairo_stroke(cr);
		cairo_arc(cr, ox, oy, 62, 3.34, 6.08);
		cairo_stroke(cr);
	} else {
		for (int i = -2; i < 12; i++) {
			cairo_set_source_rgba(cr, ac[0], ac[1], ac[2], 0.22);
			cairo_set_line_width(cr, 2.0);
			motif_line(cr, i * 34, height, i * 34 + 80, 0);
		}
	}
	cairo_restore(cr);
}

static GtkWidget *new_motif_widget(int height) {
	GtkWidget *w = gtk_drawing_area_new();
	gtk_widget_set_hexpand(w, TRUE);
	gtk_widget_set_vexpand(w, FALSE);
	gtk_widget_set_size_request(w, -1, height);
	gtk_widget_set_overflow(w, GTK_OVERFLOW_HIDDEN);
	MotifData *d = g_new0(MotifData, 1);
	d->kind = g_strdup("pattern");
	d->surface[0] = 0.1; d->surface[1] = 0.14; d->surface[2] = 0.2;
	d->bg[0] = 0.06; d->bg[1] = 0.09; d->bg[2] = 0.13;
	d->accent[0] = 0.2; d->accent[1] = 0.5; d->accent[2] = 0.95;
	d->text[0] = 0.9; d->text[1] = 0.92; d->text[2] = 0.96;
	gtk_drawing_area_set_draw_func(GTK_DRAWING_AREA(w), motif_draw_cb, d, NULL);
	g_object_set_data_full(G_OBJECT(w), "motif-data", d, motif_data_free);
	return w;
}

static void motif_set(void *w, const char *kind,
		double ar, double ag, double ab, double tr, double tg, double tb,
		double sr, double sg, double sb, double br, double bg, double bb) {
	MotifData *d = g_object_get_data(G_OBJECT(w), "motif-data");
	if (d == NULL) return;
	g_free(d->kind);
	d->kind = g_strdup(kind != NULL ? kind : "pattern");
	d->accent[0] = ar; d->accent[1] = ag; d->accent[2] = ab;
	d->text[0] = tr; d->text[1] = tg; d->text[2] = tb;
	d->surface[0] = sr; d->surface[1] = sg; d->surface[2] = sb;
	d->bg[0] = br; d->bg[1] = bg; d->bg[2] = bb;
	gtk_widget_queue_draw((GtkWidget *)w);
}

static int motif_set_image(void *w, const void *data, gsize len) {
	MotifData *d = g_object_get_data(G_OBJECT(w), "motif-data");
	if (d == NULL) return 0;
	if (data == NULL || len == 0) {
		g_free(d->pixels);
		d->pixels = NULL;
		d->tex_w = 0;
		d->tex_h = 0;
		gtk_widget_queue_draw((GtkWidget *)w);
		return 1;
	}
	GBytes *bytes = g_bytes_new(data, len);
	GError *err = NULL;
	GdkTexture *texture = gdk_texture_new_from_bytes(bytes, &err);
	g_bytes_unref(bytes);
	if (texture == NULL) {
		if (err != NULL) g_error_free(err);
		return 0;
	}
	int tw = gdk_texture_get_width(texture);
	int th = gdk_texture_get_height(texture);
	if (tw <= 0 || th <= 0) {
		g_object_unref(texture);
		return 0;
	}
	guchar *pixels = g_try_malloc_n((gsize)tw * (gsize)th, 4);
	if (pixels == NULL) {
		g_object_unref(texture);
		return 0;
	}
	gdk_texture_download(texture, pixels, (gsize)tw * 4);
	g_object_unref(texture);
	g_free(d->pixels);
	d->pixels = pixels;
	d->tex_w = tw;
	d->tex_h = th;
	gtk_widget_queue_draw((GtkWidget *)w);
	return 1;
}

static void backdrop_emblem(cairo_t *cr, MotifData *d, int width, int height) {
	const char *kind = d->kind != NULL ? d->kind : "";
	double ac[3] = {d->accent[0], d->accent[1], d->accent[2]};
	double tx[3] = {d->text[0], d->text[1], d->text[2]};
	double ex = width * 0.83;
	double ey = height * 0.56;
	for (int i = 0; i < 4; i++) {
		cairo_set_source_rgba(cr, ac[0], ac[1], ac[2], 0.18 - i * 0.035);
		cairo_set_line_width(cr, 1.5);
		cairo_arc(cr, ex, ey, 92 + i * 48, 0, 6.283185307179586);
		cairo_stroke(cr);
	}
	cairo_set_source_rgba(cr, tx[0], tx[1], tx[2], 0.12);
	cairo_set_line_width(cr, 1.0);
	for (int y = 0; y < height; y += 48) motif_line(cr, 0, y, width, y);
	if (strcmp(kind, "darksouls") == 0) {
		cairo_set_source_rgba(cr, ac[0], ac[1], ac[2], 0.40);
		cairo_set_line_width(cr, 4.0);
		for (int i = 0; i < 3; i++) {
			cairo_arc(cr, ex, ey, 34 + i * 22, 0.55, 5.73);
			cairo_stroke(cr);
		}
		cairo_move_to(cr, ex, ey + 76);
		cairo_line_to(cr, ex, ey - 82);
		cairo_stroke(cr);
	} else if (strcmp(kind, "metalgear") == 0) {
		cairo_set_source_rgba(cr, ac[0], ac[1], ac[2], 0.52);
		cairo_set_line_width(cr, 2.0);
		cairo_arc(cr, ex, ey, 54, 0, 6.283185307179586);
		cairo_stroke(cr);
		motif_line(cr, ex - 90, ey, ex + 90, ey);
		motif_line(cr, ex, ey - 90, ex, ey + 90);
		cairo_set_source_rgba(cr, tx[0], tx[1], tx[2], 0.20);
		for (int i = -4; i <= 4; i++) {
			motif_line(cr, width * 0.16 + i * 26, 0, width * 0.16 + i * 26, height);
		}
	} else if (strcmp(kind, "callofduty") == 0) {
		cairo_set_source_rgba(cr, ac[0], ac[1], ac[2], 0.55);
		cairo_set_line_width(cr, 2.5);
		cairo_arc(cr, ex, ey, 58, 0, 6.283185307179586);
		cairo_stroke(cr);
		motif_line(cr, ex - 104, ey, ex + 104, ey);
		motif_line(cr, ex, ey - 104, ex, ey + 104);
		cairo_set_source_rgba(cr, tx[0], tx[1], tx[2], 0.22);
		cairo_set_line_width(cr, 7.0);
		for (int i = -4; i < 9; i++) motif_line(cr, i * 56, height, i * 56 + 84, height - 90);
	} else if (strcmp(kind, "assassinscreed") == 0) {
		double sz = 68.0;
		cairo_set_source_rgba(cr, ac[0], ac[1], ac[2], 0.58);
		cairo_set_line_width(cr, 3.5);
		cairo_move_to(cr, ex, ey - sz);
		cairo_line_to(cr, ex + sz, ey + sz);
		cairo_line_to(cr, ex - sz, ey + sz);
		cairo_close_path(cr);
		cairo_stroke(cr);
		cairo_move_to(cr, ex, ey - sz * 0.28);
		cairo_line_to(cr, ex + sz * 0.46, ey + sz * 0.62);
		cairo_line_to(cr, ex - sz * 0.46, ey + sz * 0.62);
		cairo_close_path(cr);
		cairo_stroke(cr);
		cairo_set_source_rgba(cr, tx[0], tx[1], tx[2], 0.24);
		cairo_set_line_width(cr, 2.0);
		cairo_arc(cr, ex, ey, 118, 0.25, 2.90);
		cairo_stroke(cr);
		cairo_arc(cr, ex, ey, 118, 3.38, 6.03);
		cairo_stroke(cr);
	} else if (strcmp(kind, "matrix") == 0) {
		cairo_set_source_rgba(cr, ac[0], ac[1], ac[2], 0.45);
		for (int col = 0; col < 9; col++) {
			double x = width * 0.62 + col * 30;
			for (int row = 0; row < height; row += 22) {
				double len = 6 + ((col * 5 + row) % 14);
				cairo_rectangle(cr, x, row + 4, 4.0, len);
				cairo_fill(cr);
			}
		}
	} else if (strcmp(kind, "cyberpunk") == 0 || strcmp(kind, "vaporwave") == 0) {
		cairo_set_source_rgba(cr, ac[0], ac[1], ac[2], 0.40);
		cairo_set_line_width(cr, 2.0);
		double horizon = height * 0.62;
		motif_line(cr, 0, horizon, width, horizon);
		for (int i = -8; i <= 8; i++) {
			motif_line(cr, width * 0.72 + i * 32, horizon, width * 0.72 + i * 120, height);
		}
		for (int i = 1; i < 6; i++) {
			double y = horizon + (height - horizon) * i * i / 36.0;
			motif_line(cr, 0, y, width, y);
		}
	} else {
		cairo_set_source_rgba(cr, ac[0], ac[1], ac[2], 0.34);
		cairo_set_line_width(cr, 3.0);
		for (int i = 0; i < 3; i++) {
			cairo_arc(cr, ex, ey, 58 + i * 34, -0.7, 2.2);
			cairo_stroke(cr);
		}
	}
}

static void backdrop_draw_cb(GtkDrawingArea *area, cairo_t *cr, int width, int height,
		gpointer data) {
	(void)area;
	MotifData *d = (MotifData *)data;
	if (d == NULL || width < 20 || height < 20) return;
	cairo_set_source_rgba(cr, d->bg[0], d->bg[1], d->bg[2], 1.0);
	cairo_paint(cr);
	if (d->pixels != NULL && d->tex_w > 0 && d->tex_h > 0) {
		motif_draw_cover(cr, d, width, height, 0.82);
	}
	cairo_pattern_t *veil = cairo_pattern_create_linear(0, 0, 0, height);
	cairo_pattern_add_color_stop_rgba(veil, 0.0, d->bg[0], d->bg[1], d->bg[2], 0.30);
	cairo_pattern_add_color_stop_rgba(veil, 0.45, d->bg[0], d->bg[1], d->bg[2], 0.26);
	cairo_pattern_add_color_stop_rgba(veil, 1.0, d->bg[0], d->bg[1], d->bg[2], 0.68);
	cairo_set_source(cr, veil);
	cairo_paint(cr);
	cairo_pattern_destroy(veil);
	cairo_pattern_t *glow = cairo_pattern_create_radial(
		width * 0.83, height * 0.56, 10,
		width * 0.83, height * 0.56, width * 0.70);
	cairo_pattern_add_color_stop_rgba(glow, 0.0, d->accent[0], d->accent[1], d->accent[2], 0.30);
	cairo_pattern_add_color_stop_rgba(glow, 0.45, d->accent[0], d->accent[1], d->accent[2], 0.08);
	cairo_pattern_add_color_stop_rgba(glow, 1.0, d->bg[0], d->bg[1], d->bg[2], 0.0);
	cairo_set_source(cr, glow);
	cairo_paint(cr);
	cairo_pattern_destroy(glow);
	backdrop_emblem(cr, d, width, height);
}

static GtkWidget *new_backdrop_widget(void) {
	GtkWidget *w = gtk_drawing_area_new();
	gtk_widget_set_hexpand(w, TRUE);
	gtk_widget_set_vexpand(w, TRUE);
	gtk_widget_set_halign(w, GTK_ALIGN_FILL);
	gtk_widget_set_valign(w, GTK_ALIGN_FILL);
	gtk_widget_set_overflow(w, GTK_OVERFLOW_HIDDEN);
	gtk_widget_set_can_target(w, FALSE);
	MotifData *d = g_new0(MotifData, 1);
	d->kind = g_strdup("pattern");
	d->surface[0] = 0.1; d->surface[1] = 0.14; d->surface[2] = 0.2;
	d->bg[0] = 0.06; d->bg[1] = 0.09; d->bg[2] = 0.13;
	d->accent[0] = 0.2; d->accent[1] = 0.5; d->accent[2] = 0.95;
	d->text[0] = 0.9; d->text[1] = 0.92; d->text[2] = 0.96;
	gtk_drawing_area_set_draw_func(GTK_DRAWING_AREA(w), backdrop_draw_cb, d, NULL);
	g_object_set_data_full(G_OBJECT(w), "motif-data", d, motif_data_free);
	return w;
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
	"math"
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
	changedHandlers = make(map[unsafe.Pointer]func())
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

//export goEntryChanged
func goEntryChanged(data unsafe.Pointer) {
	if fn := changedHandlers[data]; fn != nil {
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

var (
	frameMu  sync.Mutex
	frameFns = make(map[uint32]func() bool)
	frameSeq uint32
)

//export goFrame
func goFrame(data unsafe.Pointer) C.gboolean {
	id := uint32(uintptr(data))
	frameMu.Lock()
	fn := frameFns[id]
	if fn == nil {
		frameMu.Unlock()
		return C.FALSE
	}
	frameMu.Unlock()
	if fn() {
		return C.TRUE
	}
	frameMu.Lock()
	delete(frameFns, id)
	frameMu.Unlock()
	return C.FALSE
}

// FrameAdd runs f about once per 60 Hz frame until it returns false. It is
// used for short animations such as the About avatar spin.
func FrameAdd(f func() bool) {
	if f == nil {
		return
	}
	frameMu.Lock()
	frameSeq++
	if frameSeq == 0 {
		frameSeq++
	}
	id := frameSeq
	frameFns[id] = f
	frameMu.Unlock()
	C.add_frame(C.guint(id))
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
	hoverText := C.CString(st.hoverLabel())
	defer C.free(unsafe.Pointer(hoverText))
	C.draw_donut(cr, width, height, vals, C.int(len(st.slices)), colors,
		C.double(st.trackColor[0]), C.double(st.trackColor[1]), C.double(st.trackColor[2]),
		C.double(st.textColor[0]), C.double(st.textColor[1]), C.double(st.textColor[2]),
		center, C.int(st.hover), hoverText)
}

// donutHoverLabel returns the centre text shown while a slice is hovered.
func (st *donutState) hoverLabel() string {
	if st.hover < 0 || st.hover >= len(st.slices) || st.hover >= len(st.hoverLabels) {
		return ""
	}
	return st.hoverLabels[st.hover]
}

//export goDonutMotion
func goDonutMotion(data unsafe.Pointer, x, y C.double, width, height C.int) {
	st := donutStates[data]
	if st == nil {
		return
	}
	idx := DonutSliceAt(float64(x), float64(y), float64(width), float64(height), st.slices)
	if idx != st.hover {
		st.hover = idx
		C.queue_redraw_widget((*C.GtkWidget)(data))
		if st.onHover != nil {
			st.onHover(idx)
		}
	}
}

//export goDonutLeave
func goDonutLeave(data unsafe.Pointer) {
	st := donutStates[data]
	if st == nil || st.hover == -1 {
		return
	}
	st.hover = -1
	C.queue_redraw_widget((*C.GtkWidget)(data))
	if st.onHover != nil {
		st.onHover(-1)
	}
}

// DonutSliceAt returns the slice under (x, y) inside a square donut chart of
// width×height pixels, or -1 when the pointer is outside the ring or there
// are no positive values. It uses the same geometry as draw_donut.
func DonutSliceAt(x, y, width, height float64, values []float64) int {
	if width <= 0 || height <= 0 || len(values) == 0 {
		return -1
	}
	side := math.Min(width, height)
	radius := side/2.0 - 6.0
	if radius <= 4.0 {
		return -1
	}
	thickness := radius * 0.30
	mid := radius - thickness/2.0
	dx := x - width/2.0
	dy := y - height/2.0
	dist := math.Hypot(dx, dy)
	half := thickness * 0.72
	if dist < mid-half || dist > mid+half {
		return -1
	}
	total := 0.0
	for _, v := range values {
		if v > 0 {
			total += v
		}
	}
	if total <= 0 {
		return -1
	}
	angle := math.Atan2(dy, dx) + math.Pi/2.0
	for angle < 0 {
		angle += 2 * math.Pi
	}
	angle = math.Mod(angle, 2*math.Pi)
	acc := 0.0
	last := -1
	for i, v := range values {
		if v <= 0 {
			continue
		}
		last = i
		sweep := 2 * math.Pi * v / total
		if angle < acc+sweep {
			return i
		}
		acc += sweep
	}
	return last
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
	hover := st.activeIndex()
	line1, line2 := st.hoverLines(hover)
	c1 := C.CString(line1)
	defer C.free(unsafe.Pointer(c1))
	c2 := C.CString(line2)
	defer C.free(unsafe.Pointer(c2))
	C.draw_chart(cr, width, height, first, C.int(len(st.first)), second, C.int(len(st.second)),
		C.double(st.max),
		C.double(st.firstColor[0]), C.double(st.firstColor[1]), C.double(st.firstColor[2]),
		C.double(st.secondColor[0]), C.double(st.secondColor[1]), C.double(st.secondColor[2]),
		C.double(st.gridColor[0]), C.double(st.gridColor[1]), C.double(st.gridColor[2]),
		cBool(st.filled),
		C.int(hover), c1, c2,
		C.double(st.textColor[0]), C.double(st.textColor[1]), C.double(st.textColor[2]),
		C.double(st.surfaceColor[0]), C.double(st.surfaceColor[1]), C.double(st.surfaceColor[2]))
}

// chartIndexAt maps a pointer x coordinate to the nearest sample index.
func chartIndexAt(x, width float64, n int) int {
	if n <= 0 {
		return -1
	}
	if n == 1 {
		return 0
	}
	const pad = 14.0
	plotW := width - 2*pad
	if plotW <= 0 || x < pad-8 || x > width-pad+8 {
		return -1
	}
	idx := int(math.Round((x - pad) / plotW * float64(n-1)))
	if idx < 0 {
		idx = 0
	}
	if idx >= n {
		idx = n - 1
	}
	return idx
}

//export goChartMotion
func goChartMotion(data unsafe.Pointer, x, y C.double, width, height C.int) {
	st := chartStates[data]
	if st == nil {
		return
	}
	idx := chartIndexAt(float64(x), float64(width), len(st.first))
	if float64(y) < 0 || float64(y) > float64(height) {
		idx = -1
	}
	if idx != st.hover {
		st.hover = idx
		C.queue_redraw_widget((*C.GtkWidget)(data))
	}
}

//export goChartLeave
func goChartLeave(data unsafe.Pointer) {
	st := chartStates[data]
	if st == nil || st.hover == -1 {
		return
	}
	st.hover = -1
	C.queue_redraw_widget((*C.GtkWidget)(data))
}

//export goChartClick
func goChartClick(data unsafe.Pointer, x, y C.double) {
	st := chartStates[data]
	if st == nil {
		return
	}
	idx := st.hover
	if idx < 0 {
		return
	}
	if st.pinned == idx {
		st.pinned = -1
	} else {
		st.pinned = idx
	}
	C.queue_redraw_widget((*C.GtkWidget)(data))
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

// SystemPrefersDark reports whether the desktop settings ask for a dark theme,
// reading the desktop colour scheme without being fooled by SetPreferDark.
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

// ConnectChanged registers f to run whenever the field text changes.
func (e *Entry) ConnectChanged(f func()) {
	changedHandlers[e.p] = f
	C.connect_entry_changed(e.p, e.p)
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
	textColor, surfaceColor [3]float64
	filled                  bool
	labels                  []string
	firstLabel, secondLabel string
	format                  func(float64) string
	hover, pinned           int
}

// activeIndex is the sample shown in the chart callout: hover wins over pin.
func (st *chartState) activeIndex() int {
	n := max(len(st.first), len(st.second))
	if n == 0 {
		return -1
	}
	idx := st.hover
	if idx < 0 {
		idx = st.pinned
	}
	if idx < 0 || idx >= n {
		return -1
	}
	return idx
}

// hoverLines builds the two callout lines of the active sample.
func (st *chartState) hoverLines(idx int) (string, string) {
	if idx < 0 {
		return "", ""
	}
	label := ""
	if idx < len(st.labels) {
		label = st.labels[idx]
	}
	format := st.format
	if format == nil {
		format = func(v float64) string { return strconv.FormatFloat(v, 'f', 2, 64) }
	}
	var parts []string
	if idx < len(st.first) {
		name := st.firstLabel
		if name == "" {
			name = "1"
		}
		parts = append(parts, name+": "+format(st.first[idx]))
	}
	if idx < len(st.second) {
		name := st.secondLabel
		if name == "" {
			name = "2"
		}
		parts = append(parts, name+": "+format(st.second[idx]))
	}
	return label, strings.Join(parts, " · ")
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
		firstColor:   [3]float64{0.23, 0.51, 0.96},
		secondColor:  [3]float64{0.85, 0.55, 0.1},
		gridColor:    [3]float64{0.55, 0.6, 0.68},
		textColor:    [3]float64{0.12, 0.16, 0.22},
		surfaceColor: [3]float64{1, 1, 1},
		max:          1,
		filled:       filled,
		hover:        -1,
		pinned:       -1,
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
	n := len(c.state.first)
	if len(c.state.second) > n {
		n = len(c.state.second)
	}
	if n == 0 {
		c.state.hover, c.state.pinned = -1, -1
	} else if c.state.pinned >= n {
		c.state.pinned = n - 1
	}
	if c.state.hover >= n {
		c.state.hover = -1
	}
	C.queue_redraw_widget(c.c())
}

// SetFilled enables or disables the translucent area below each line.
func (c *Chart) SetFilled(filled bool) {
	c.state.filled = filled
	C.queue_redraw_widget(c.c())
}

// SetColors changes the line colours and grid colour from "#rrggbb" strings.
func (c *Chart) SetColors(firstHex, secondHex, gridHex string) {
	c.state.firstColor = parseHexColor(firstHex)
	c.state.secondColor = parseHexColor(secondHex)
	c.state.gridColor = parseHexColor(gridHex)
	C.queue_redraw_widget(c.c())
}

// SetChrome changes the callout text and background colours.
func (c *Chart) SetChrome(textHex, surfaceHex string) {
	c.state.textColor = parseHexColor(textHex)
	c.state.surfaceColor = parseHexColor(surfaceHex)
	C.queue_redraw_widget(c.c())
}

// SetLabels sets the sample labels shown on the first callout line, usually
// timestamps. Extra or missing labels are ignored safely.
func (c *Chart) SetLabels(labels []string) {
	c.state.labels = append([]string(nil), labels...)
	C.queue_redraw_widget(c.c())
}

// SetValueFormat sets how hovered values are formatted and the series names
// shown before them. Hovering guides the pointer and clicking pins the sample.
func (c *Chart) SetValueFormat(format func(float64) string, firstLabel, secondLabel string) {
	c.state.format = format
	c.state.firstLabel = firstLabel
	c.state.secondLabel = secondLabel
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
	slices      []float64
	palette     []string
	colorsFlat  []float64
	textColor   [3]float64
	trackColor  [3]float64
	center      string
	hover       int
	hoverLabels []string
	onHover     func(int)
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
		hover:      -1,
	}
	donutStates[ptr] = st
	C.set_donut_draw_data(w, ptr)
	return &DonutChart{Widget: Widget{p: ptr}, state: st}
}

// SetSlices replaces the slice values and the short centre text.
func (d *DonutChart) SetSlices(values []float64, center string) {
	d.state.slices = append([]float64(nil), values...)
	d.state.center = center
	wasHover := d.state.hover
	d.state.hover = -1
	if wasHover >= 0 && d.state.onHover != nil {
		d.state.onHover(-1)
	}
	d.state.rebuildColors()
	C.queue_redraw_widget(d.c())
}

// SetHoverLabels sets the short centre text shown while each slice is
// hovered. Missing labels leave the default centre text visible.
func (d *DonutChart) SetHoverLabels(labels []string) {
	d.state.hoverLabels = append([]string(nil), labels...)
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

// SetOnHover registers a callback invoked when the hovered slice changes,
// with the slice index or -1 when the pointer leaves the ring.
func (d *DonutChart) SetOnHover(f func(int)) { d.state.onHover = f }

// Avatar is a clipped square portrait widget that can load a file, rotate for
// the easter egg animation and fall back to a simple silhouette.
type Avatar struct{ Widget }

// NewAvatar creates a square portrait of size pixels.
func NewAvatar(size int) *Avatar {
	return &Avatar{Widget{p: unsafe.Pointer(C.new_avatar_widget(C.int(size)))}}
}

// Load replaces the portrait image with the file at path; false keeps the
// current image or silhouette when decoding fails.
func (a *Avatar) Load(path string) bool {
	if path == "" {
		return false
	}
	cp := cString(path)
	defer freeString(cp)
	return C.avatar_set_file(a.p, cp) != 0
}

// SetAngle rotates the clipped portrait image by degrees.
func (a *Avatar) SetAngle(deg float64) { C.avatar_set_angle(a.p, C.double(deg)) }

// SetColors changes the fallback silhouette, background and text colours.
func (a *Avatar) SetColors(bgHex, accentHex, textHex string) {
	bg, accent, text := parseHexColor(bgHex), parseHexColor(accentHex), parseHexColor(textHex)
	C.avatar_set_colors(a.p,
		C.double(bg[0]), C.double(bg[1]), C.double(bg[2]),
		C.double(accent[0]), C.double(accent[1]), C.double(accent[2]),
		C.double(text[0]), C.double(text[1]), C.double(text[2]))
}

// --- Overlay ---------------------------------------------------------------

// Overlay wraps a GtkOverlay whose main child paints a full-window wallpaper
// and whose overlaid children hold the interface on top.
type Overlay struct{ Widget }

// NewOverlay creates an empty overlay.
func NewOverlay() *Overlay {
	return &Overlay{Widget{p: unsafe.Pointer(C.gtk_overlay_new())}}
}

// SetChild sets the main full-size child drawn below every overlay child.
func (o *Overlay) SetChild(child Widgetter) {
	C.gtk_overlay_set_child((*C.GtkOverlay)(o.p), child.gtkWidget().c())
}

// AddOverlay adds a child painted on top of the main child.
func (o *Overlay) AddOverlay(child Widgetter) {
	C.gtk_overlay_add_overlay((*C.GtkOverlay)(o.p), child.gtkWidget().c())
}

// setMotifColors updates the motif kind and palette of a drawing widget.
func setMotifColors(ptr unsafe.Pointer, kind, accentHex, textHex, surfaceHex, bgHex string) {
	ac, tx := parseHexColor(accentHex), parseHexColor(textHex)
	sf, bg := parseHexColor(surfaceHex), parseHexColor(bgHex)
	ck := cString(kind)
	defer freeString(ck)
	C.motif_set(ptr, ck,
		C.double(ac[0]), C.double(ac[1]), C.double(ac[2]),
		C.double(tx[0]), C.double(tx[1]), C.double(tx[2]),
		C.double(sf[0]), C.double(sf[1]), C.double(sf[2]),
		C.double(bg[0]), C.double(bg[1]), C.double(bg[2]))
}

// setWidgetImage decodes JPEG bytes into a texture and stores its pixels for
// Cairo painting. An empty slice clears the image; false means decode failed.
func setWidgetImage(ptr unsafe.Pointer, data []byte) bool {
	if len(data) == 0 {
		return C.motif_set_image(ptr, nil, 0) != 0
	}
	cd := C.CBytes(data)
	defer C.free(cd)
	return C.motif_set_image(ptr, cd, C.gsize(len(data))) != 0
}

// Motif is a wide minimalist wallpaper-like banner drawn with Cairo for
// unlockable extra themes. Bundled images are drawn with transparency
// gradients and procedural motifs on top.
type Motif struct{ Widget }

// NewMotif creates a motif banner of height pixels.
func NewMotif(height int) *Motif {
	return &Motif{Widget{p: unsafe.Pointer(C.new_motif_widget(C.int(height)))}}
}

// SetMotif selects the pattern and updates its colours from "#rrggbb" values.
func (m *Motif) SetMotif(kind, accentHex, textHex, surfaceHex, bgHex string) {
	setMotifColors(m.p, kind, accentHex, textHex, surfaceHex, bgHex)
}

// SetImage loads an embedded JPEG wallpaper; empty data clears it.
func (m *Motif) SetImage(data []byte) bool { return setWidgetImage(m.p, data) }

// Backdrop is the full-window wallpaper layer behind the interface for
// unlockable extra themes.
type Backdrop struct{ Widget }

// NewBackdrop creates a hidden full-window backdrop canvas.
func NewBackdrop() *Backdrop {
	return &Backdrop{Widget{p: unsafe.Pointer(C.new_backdrop_widget())}}
}

// SetBackdrop selects the emblem and colours of the backdrop.
func (b *Backdrop) SetBackdrop(kind, accentHex, textHex, surfaceHex, bgHex string) {
	setMotifColors(b.p, kind, accentHex, textHex, surfaceHex, bgHex)
}

// SetImage loads an embedded JPEG wallpaper; empty data clears it.
func (b *Backdrop) SetImage(data []byte) bool { return setWidgetImage(b.p, data) }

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
