//go:build !darwin

package windowsource

func onScreen() []Seen { return nil }

func number(string) int { return 0 }

func room(string) Frame { return Frame{} }

func fixed(string) bool { return false }

func move(string, int, int) {}

func closeWindow(string) {}

func press(string, int) bool { return false }
