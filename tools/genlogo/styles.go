package main

// styles lists the logo styles; the first is the default. Names must match
// config.IconStyles (checked by internal/tray tests via the embedded files).
var styles = []struct {
	name string
	logo logo
}{
	{"classic", classic()},
	{"screen", screen()},
	{"line", line()},
	{"night", night()},
}

var white = hex("#FFFFFF")

func squircle() shape { return roundRect(v(256, 256), 256, 256, 112) }

// classic: white cat head on an orange-red tile, play button cut out of the
// face. The original logo.
func classic() logo {
	earL := triangle(v(112, 232), v(123, 67), v(230, 154))
	head := union(ellipse(v(256, 287), 169, 148), earL, mirror(earL))
	play := roundTriangle(v(210, 204), v(210, 370), v(354, 287), 26)
	return logo{
		{shape: squircle(), paint: linear(v(0, 0), v(0, 512), hex("#FF8A3D"), hex("#F2545B"))},
		{shape: subtract(head, play), paint: solid(white)},
	}
}

// screen: a TV whose top grows cat ears, playing on its screen. Casting to
// a screen, literally.
func screen() logo {
	bg := linear(v(0, 0), v(512, 512), hex("#A855F7"), hex("#4F46E5"))
	earL := roundTriangle(v(92, 214), v(124, 70), v(240, 182), 20)
	body := smoothUnion(22, roundRect(v(256, 300), 182, 130, 64), earL, mirror(earL))
	glass := roundRect(v(256, 294), 144, 90, 38)
	return logo{
		{shape: squircle(), paint: bg},
		{shape: translate(body, v(0, 16)), paint: solid(hex("#1E1B4B").alpha(0.28)), blur: 36},
		{shape: subtract(body, glass), paint: solid(white)},
		{shape: roundTriangle(v(224, 242), v(224, 346), v(314, 294), 16), paint: solid(white)},
	}
}

// line: a cat head outline around a play button on a teal disc.
func line() logo {
	earL := roundTriangle(v(116, 240), v(138, 100), v(234, 178), 22)
	head := smoothUnion(30, ellipse(v(256, 294), 156, 128), earL, mirror(earL))
	return logo{
		{shape: circle(v(256, 256), 250), paint: linear(v(0, 0), v(512, 512), hex("#2DD4BF"), hex("#0284C7"))},
		{shape: stroke(head, 38), paint: solid(white)},
		{shape: roundTriangle(v(226, 240), v(226, 348), v(320, 294), 16), paint: solid(white)},
	}
}

// night: a glowing golden cat head under a few stars, for dark taskbars.
func night() logo {
	earL := roundTriangle(v(104, 250), v(116, 66), v(238, 168), 18)
	head := smoothUnion(18, ellipse(v(256, 302), 166, 140), earL, mirror(earL))
	play := roundTriangle(v(212, 232), v(212, 372), v(334, 302), 24)
	star := solid(white.alpha(0.9))
	return logo{
		{shape: squircle(), paint: linear(v(0, 0), v(0, 512), hex("#3730A3"), hex("#0F172A"))},
		{shape: circle(v(84, 96), 9), paint: star},
		{shape: circle(v(430, 84), 7), paint: star},
		{shape: circle(v(456, 160), 5), paint: star},
		{shape: subtract(head, play), paint: solid(hex("#F59E0B").alpha(0.45)), blur: 70},
		{shape: subtract(head, play), paint: linear(v(0, 150), v(0, 450), hex("#FDE68A"), hex("#F59E0B"))},
	}
}
