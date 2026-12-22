#ifndef VGIO_WINDOWSOURCE_DARWIN_H
#define VGIO_WINDOWSOURCE_DARWIN_H

typedef struct {
	int number;
	double x, y, width, height;
} VgioSeen;

extern int vgio_windowsource_on_screen(VgioSeen *out, int max);
extern int vgio_windowsource_number(const char *title);
extern VgioSeen vgio_windowsource_room(const char *title);
extern int vgio_windowsource_fixed(const char *title);
extern void vgio_windowsource_move(const char *title, double x, double y);
extern void vgio_windowsource_close(const char *title);
extern int vgio_windowsource_press(const char *key, int code);

#endif
