package main

import (
	"os"
	"path/filepath"
)

// craftedJobs are the hand-written edge cases: invalid values, empty values,
// !important, unknown properties, case variations, whitespace quirks, the
// keywords, colours, lengths, calc()/var(), font normalisation and the content
// property parts.
func craftedJobs(root, tmp string) []job {
	d := func(prop, value string) decl { return decl{Prop: prop, Value: value} }
	di := func(prop, value string) decl { return decl{Prop: prop, Value: value, Important: true} }
	var jobs []job
	add := func(name string, decls ...decl) {
		jobs = append(jobs, job{Name: "crafted/" + name, Type: "style", Base: "fixtures", Decls: decls})
	}
	addParent := func(name string, parent []decl, decls ...decl) {
		jobs = append(jobs, job{Name: "crafted/" + name, Type: "style", Base: "fixtures", Parent: parent, Decls: decls})
	}
	addMerge := func(name string, merge [][]decl, decls ...decl) {
		jobs = append(jobs, job{Name: "crafted/" + name, Type: "style", Base: "fixtures", Merge: merge, Decls: decls})
	}

	// --- shorthands ---------------------------------------------------------
	add("margin-quad", d("margin", "1em 2px 3pt 4%"))
	add("margin-trio", d("margin", "1em 2px 3pt"))
	add("margin-pair", d("margin", "1em 2px"))
	add("margin-one", d("margin", "1em"))
	add("margin-auto", d("margin", "auto"))
	add("margin-none", d("margin", "none"))
	add("margin-empty", d("margin", ""))
	add("margin-five", d("margin", "1px 2px 3px 4px 5px"))
	add("margin-zero", d("margin", "0"))
	add("margin-neg", d("margin", "-1em -2px"))
	add("margin-garbage", d("margin", "foo"))
	add("padding-quad", d("padding", "1px 2% 3em 4pt"))
	add("padding-neg", d("padding", "-5px"))
	add("padding-none", d("padding", "none"))
	add("border-full", d("border", "1px solid red"))
	add("border-style-only", d("border", "solid"))
	add("border-width-only", d("border", "2px"))
	add("border-color-only", d("border", "red"))
	add("border-empty", d("border", ""))
	add("border-dup", d("border", "1px 2px solid"))
	add("border-hex", d("border", "thin dashed #abc"))
	add("border-side", d("border-top", "3px double currentcolor"))
	add("border-side-right", d("border-right", "hidden"))
	add("border-width-quad", d("border-width", "1px 2px 3px"))
	add("border-style-quad", d("border-style", "solid none"))
	add("border-color-quad", d("border-color", "red blue"))
	add("border-color-quad2", d("border-color", "red blue green white"))
	add("border-radius-quad", d("border-radius", "1px 2px 3px 4px"))
	add("border-radius-pct", d("border-radius", "50% 25%"))
	add("border-radius-neg", d("border-radius", "-1px"))
	add("font-full", d("font", "italic small-caps bold 12px/1.5 Arial, sans-serif"))
	add("font-plain", d("font", "12px sans-serif"))
	add("font-quoted", d("font", "12px 'Times New Roman', serif"))
	add("font-quoted-space", d("font", "12px Times New Roman"))
	add("font-lineheight", d("font", "bold 2em/2.5 Courier"))
	add("font-slash-nosize", d("font", "italic/2 Arial"))
	add("font-nofamily", d("font", "italic bold 12px"))
	add("font-nosize", d("font", "italic Arial"))
	add("font-toomany", d("font", "italic small-caps bold 700 12px Arial"))
	add("font-dup", d("font", "italic italic 12px Arial"))
	add("font-zero", d("font", "0 monospace"))
	add("font-sizenumber", d("font", "12 sans-serif"))
	add("font-keywordsize", d("font", "x-large serif"))
	add("font-relative", d("font", "smaller serif"))
	add("font-unitsize", d("font", "1.5em/3 cursive"))
	add("font-pctsize", d("font", "200% fantasy"))
	add("font-badlineheight", d("font", "12px/xx-small Arial"))
	add("font-weight-only", d("font", "700 12px Arial"))
	add("font-normal", d("font", "normal normal normal 12px Arial"))
	add("background-full", d("background", "url(images/onpay-logo.png) no-repeat 10% 50% / cover #fff"))
	add("background-color-only", d("background", "red"))
	add("background-none", d("background", "none"))
	add("background-attachment", d("background", "fixed scroll red"))
	add("background-pos-only", d("background", "left top"))
	add("background-size-only", d("background", "/ 50% 50%"))
	add("background-url-quoted", d("background", `url("images/onpay-logo.png")`))
	add("background-url-space", d("background", "url( images/onpay-logo.png )"))
	add("background-currentcolor", d("background", "currentcolor"))
	add("list-style-full", d("list-style", "inside url(images/onpay-logo.png) disc"))
	add("list-style-none1", d("list-style", "none"))
	add("list-style-none2", d("list-style", "none none"))
	add("list-style-none3", d("list-style", "none none none"))
	add("list-style-mixed", d("list-style", "none square"))
	add("list-style-mixed2", d("list-style", "square none"))
	add("list-style-url-type", d("list-style", "url(images/onpay-logo.png) upper-alpha"))
	add("list-style-dup", d("list-style", "disc disc"))
	add("outline-full", d("outline", "2px solid red"))
	add("outline-auto", d("outline", "auto"))
	add("outline-width-only", d("outline", "thick"))
	add("inset-quad", d("inset", "1px auto 3% 4em"))
	add("shorthand-inherit", d("margin", "inherit"), d("border", "inherit"))
	add("shorthand-initial", d("margin", "initial"), d("padding", "INITIAL"))
	add("shorthand-unset", d("margin", "unset"), d("font", "Unset"))

	// --- keywords -----------------------------------------------------------
	add("keyword-inherit", d("color", "inherit"), d("width", "inherit"), d("display", "inherit"))
	add("keyword-initial", d("color", "initial"), d("line-height", "initial"))
	add("keyword-unset", d("color", "unset"), d("width", "unset"))
	add("keyword-inherit-uppercase", d("color", "InHeRiT"))
	add("keyword-custom", d("--x", "initial"), d("--y", "inherit"), d("--z", "unset"))

	// --- colours ------------------------------------------------------------
	add("color-named", d("color", "red"))
	add("color-named-upper", d("color", "Blue"))
	add("color-hex3", d("color", "#1aF"))
	add("color-hex4", d("color", "#1aF8"))
	add("color-hex6", d("color", "#12aBcD"))
	add("color-hex8", d("color", "#12aBcD80"))
	add("color-hex1", d("color", "#f"))
	add("color-hex5", d("color", "#12345"))
	add("color-hex7", d("color", "#1234567"))
	add("color-hex-bad", d("color", "#ggg"))
	add("color-hex-nonhex4", d("color", "#fffg"))
	add("color-transparent", d("color", "transparent"))
	add("color-currentcolor", d("color", "currentcolor"), d("border-color", "currentcolor"))
	add("color-rgb-comma", d("color", "rgb(255, 128, 0)"))
	add("color-rgb-space", d("color", "rgb(255 128 0)"))
	add("color-rgb-slash", d("color", "rgb(255 128 0 / 0.5)"))
	add("color-rgba", d("color", "rgba(255, 128, 0, 0.5)"))
	add("color-rgb-pct", d("color", "rgb(100%, 50%, 0%)"))
	add("color-rgb-out", d("color", "rgb(300, -20, 0)"))
	add("color-rgb-frac", d("color", "rgb(12.9, 1.5, 2.4)"))
	add("color-rgb-alpha-pct", d("color", "rgb(0 0 0 / 50%)"))
	add("color-rgb-two", d("color", "rgb(1, 2)"))
	add("color-rgb-five", d("color", "rgb(1, 2, 3, 4, 5)"))
	add("color-rgb-empty", d("color", "rgb()"))
	add("color-rgb-nospace", d("color", "rgb(1  2   3)"))
	add("color-hsl", d("color", "hsl(0, 100%, 50%)"))
	add("color-cmyk", d("color", "cmyk(0, 1, 1, 0)"))
	add("color-cmyk-clamp", d("color", "cmyk(-0.5, 2, 0.25, 0)"))
	add("color-cmyk-three", d("color", "cmyk(0, 1, 1)"))
	add("color-cmyk-spaces", d("color", "cmyk( 0 , 1 , 1 , 0 )"))
	add("color-invalid", d("color", "notacolor"))
	add("color-empty", d("color", ""))
	add("color-bg-named", d("background-color", "Moccasin"))
	add("border-color-mix", d("border", "1px solid rgb(1 2 3)"))
	add("color-hex-upper-computed", d("color", "#ABCDEF"))

	// --- lengths and units --------------------------------------------------
	add("length-pt", d("margin-top", "12pt"))
	add("length-px", d("margin-top", "96px"))
	add("length-pct", d("margin-top", "50%"))
	add("length-em", d("margin-top", "2em"))
	add("length-rem", d("margin-top", "2rem"))
	add("length-ex", d("margin-top", "2ex"))
	add("length-ch", d("margin-top", "2ch"))
	add("length-vw", d("margin-top", "2vw"))
	add("length-vh", d("margin-top", "2vh"))
	add("length-in", d("margin-top", "2in"))
	add("length-cm", d("margin-top", "2cm"))
	add("length-mm", d("margin-top", "2mm"))
	add("length-pc", d("margin-top", "2pc"))
	add("length-bare", d("margin-top", "12"))
	add("length-zero", d("margin-top", "0"))
	add("length-negative", d("margin-top", "-5pt"))
	add("length-exp", d("margin-top", "1e3px"))
	add("length-plus", d("margin-top", "+2px"))
	add("length-dot", d("margin-top", ".5em"))
	add("length-bad", d("margin-top", "12zz"))
	add("length-space", d("margin-top", "  12px  "))
	add("length-quoted", d("margin-top", `"12px"`))
	add("length-multi", d("margin-top", "1px 2px"))
	add("width-pct", d("width", "50%"))
	add("width-auto", d("width", "auto"))
	add("width-neg", d("width", "-5px"))
	add("height-auto", d("height", "auto"))
	add("minwidth-none", d("min-width", "none"))
	add("minwidth-auto", d("min-width", "auto"))
	add("maxwidth-auto", d("max-width", "auto"))
	add("maxwidth-none", d("max-width", "none"))
	add("maxwidth-pct", d("max-width", "150%"))
	add("top-auto", d("top", "auto"))
	add("left-pct", d("left", "-10%"))
	add("border-width-thin", d("border-top-width", "thin"), d("border-top-style", "solid"))
	add("border-width-keywords", d("border-width", "thin medium thick 1px"))
	add("border-width-style-none", d("border-top-width", "10px"))
	add("border-width-hidden", d("border-top-width", "10px"), d("border-top-style", "hidden"))
	add("outline-offset", d("outline-offset", "2px"))
	add("border-spacing-one", d("border-spacing", "2px"))
	add("border-spacing-two", d("border-spacing", "2px 3px"))
	add("border-spacing-neg", d("border-spacing", "-2px"))
	add("text-indent-pct", d("text-indent", "10%"))
	add("word-spacing-pct", d("word-spacing", "50%"))
	add("letter-spacing-normal", d("letter-spacing", "normal"))
	add("letter-spacing-pct", d("letter-spacing", "10%"))

	// --- calc() and math functions -----------------------------------------
	add("calc-sub", d("width", "calc(100% - 2em)"))
	add("calc-add", d("margin-top", "calc(1em + 2px)"))
	add("calc-mul", d("margin-top", "calc(2 * 3px)"))
	add("calc-div", d("margin-top", "calc(10px / 4)"))
	add("calc-nested", d("margin-top", "calc(calc(1px + 2px) * 2)"))
	add("calc-nospace-sub", d("margin-top", "calc(100%-2em)"))
	add("calc-unbalanced", d("margin-top", "calc(1px + 2px"))
	add("calc-divzero", d("margin-top", "calc(1px / 0)"))
	add("calc-empty", d("margin-top", "calc()"))
	add("calc-negative", d("padding-top", "calc(1px - 2px)"))
	add("calc-negative-pct", d("width", "calc(50% - 10px)"))
	add("calc-fontsize", d("font-size", "calc(1em + 2px)"))
	add("calc-fontsize-neg", d("font-size", "calc(-2px)"))
	add("math-min", d("margin-top", "min(1px, 2px)"))
	add("math-max", d("margin-top", "max(1px, 2px)"))
	add("math-clamp", d("margin-top", "clamp(1px, 5px, 3px)"))
	add("math-round", d("margin-top", "round(2.5px, 1px)"))
	add("math-round-neg", d("margin-top", "round(-2.5px, 1px)"))
	add("math-mod", d("margin-top", "mod(7px, 3px)"))
	add("math-rem", d("margin-top", "rem(7px, 3px)"))
	add("math-sin", d("margin-top", "sin(0)"))
	add("math-pow", d("margin-top", "pow(2px, 3)"))
	add("math-hypot", d("margin-top", "hypot(3px, 4px)"))
	add("math-atan2", d("margin-top", "atan2(1, 1)"))
	add("math-log1", d("margin-top", "log(1)"))
	add("math-log2", d("margin-top", "log(8, 2)"))
	add("math-sqrt", d("margin-top", "sqrt(9px)"))
	add("math-abs", d("margin-top", "abs(-3px)"))
	add("math-sign", d("margin-top", "sign(-3px)"))
	add("math-exp", d("margin-top", "exp(0)"))
	add("math-bad", d("margin-top", "foo(1px)"))
	add("math-sin-two", d("margin-top", "sin(1, 2)"))
	add("math-comma", d("margin-top", "max(1px, min(2px, 3px))"))
	add("math-deg", d("margin-top", "calc(45deg)"))
	add("math-roundhalf", d("margin-top", "round(0.5px, 1px)"))
	add("math-roundhalfdown", d("margin-top", "round(1.5px, 1px)"))

	// --- var() ---------------------------------------------------------------
	add("var-simple", d("--x", "red"), d("color", "var(--x)"))
	add("var-spaces", d("--x", "red"), d("color", "var( --x )"))
	add("var-fallback-used", d("color", "var(--missing, blue)"))
	add("var-fallback-unused", d("--x", "red"), d("color", "var(--x, blue)"))
	add("var-fallback-empty", d("color", "var(--missing, )"))
	add("var-nested", d("--x", "var(--y)"), d("--y", "red"), d("color", "var(--x)"))
	add("var-cycle", d("--x", "var(--x)"), d("color", "var(--x)"))
	add("var-cycle2", d("--x", "var(--y)"), d("--y", "var(--x)"), d("color", "var(--x)"))
	add("var-zero", d("--x", "0"), d("margin-top", "var(--x)"))
	add("var-integer", d("--x", "2"), d("margin-top", "var(--x)"))
	add("var-in-length", d("--x", "5"), d("margin-top", "calc(var(--x) * 1px)"))
	add("var-in-shorthand", d("--x", "1px"), d("margin", "var(--x) 2px"))
	add("var-late", d("color", "var(--x)"), d("--x", "red"))
	add("var-attr", d("--x", "attr(title)"), d("content", "var(--x)"))
	add("var-width", d("--w", "50%"), d("width", "var(--w)"))
	add("var-multi", d("--x", "red"), d("--y", "blue"), d("color", "var(--x)"), d("background-color", "var(--y)"))

	// --- font properties -----------------------------------------------------
	add("fontweight-normal", d("font-weight", "normal"))
	add("fontweight-bold", d("font-weight", "bold"))
	add("fontweight-bolder", d("font-weight", "bolder"))
	add("fontweight-lighter", d("font-weight", "lighter"))
	add("fontweight-400", d("font-weight", "400"))
	add("fontweight-1000", d("font-weight", "1000"))
	add("fontweight-1001", d("font-weight", "1001"))
	add("fontweight-frac", d("font-weight", "50.9"))
	add("fontweight-exp", d("font-weight", "1e3"))
	add("fontweight-neg", d("font-weight", "-5"))
	add("fontweight-garbage", d("font-weight", "bold-ish"))
	add("fontstyle-italic", d("font-style", "Italic"))
	add("fontstyle-oblique", d("font-style", "oblique"))
	add("fontstyle-bad", d("font-style", "normalish"))
	add("fontvariant-sc", d("font-variant", "small-caps"))
	add("fontvariant-bad", d("font-variant", "unicase"))
	add("fontsize-keywords", d("font-size", "xx-large"))
	add("fontsize-small", d("font-size", "small"))
	add("fontsize-smaller", d("font-size", "smaller"))
	add("fontsize-larger", d("font-size", "larger"))
	add("fontsize-em", d("font-size", "2em"))
	add("fontsize-pct", d("font-size", "200%"))
	add("fontsize-neg", d("font-size", "-2px"))
	add("fontsize-zero", d("font-size", "0"))

	// --- line-height, text ---------------------------------------------------
	add("lineheight-normal", d("line-height", "normal"))
	add("lineheight-number", d("line-height", "1.5"))
	add("lineheight-neg-number", d("line-height", "-1"))
	add("lineheight-length", d("line-height", "20px"))
	add("lineheight-em", d("line-height", "2em"))
	add("lineheight-neg", d("line-height", "-2px"))
	add("lineheight-garbage", d("line-height", "tall"))
	add("textalign-empty", d("text-align", ""))
	add("textalign-justify", d("text-align", "JUSTIFY"))
	add("textalign-bad", d("text-align", "middle"))
	add("direction-rtl", d("direction", "rtl"))
	add("direction-rtl-align", d("direction", "rtl"), d("text-align", ""))
	add("wordbreak-breakword", d("word-break", "break-word"))
	add("wordbreak-keepall", d("word-break", "keep-all"))
	add("overflowwrap", d("word-wrap", "break-word"))
	add("whitespace", d("white-space", "pre-wrap"))
	add("texttransform", d("text-transform", "uppercase"))
	add("textdecoration", d("text-decoration", "underline overline line-through"))
	add("textdecoration-bad", d("text-decoration", "underline underline"))

	// --- counters, content, quotes -------------------------------------------
	add("counter-reset-none", d("counter-reset", "none"))
	add("counter-reset-one", d("counter-reset", "c"))
	add("counter-reset-val", d("counter-reset", "c 3"))
	add("counter-reset-multi", d("counter-reset", "c 3 c2"))
	add("counter-reset-dup", d("counter-reset", "c 3 c 5"))
	add("counter-reset-neg", d("counter-reset", "c -2"))
	add("counter-reset-bad", d("counter-reset", "c 3.5"))
	add("counter-reset-none-name", d("counter-reset", "none 3"))
	add("counter-inc-default", d("counter-increment", "c"))
	add("counter-inc-sum", d("counter-increment", "c 2 c 3"))
	add("counter-inc-badname", d("counter-increment", "inherit 1"))
	add("content-normal", d("content", "normal"))
	add("content-none", d("content", "none"))
	add("content-string", d("content", `"hello world"`))
	add("content-string-single", d("content", "'hello'"))
	add("content-string-escape", d("content", `"say \"hi\""`))
	add("content-string-hex", d("content", `"\A9 x"`))
	add("content-counter", d("content", "counter(c)"))
	add("content-counter-style", d("content", "counter(c, upper-roman)"))
	add("content-counter-badstyle", d("content", "counter(c, none)"))
	add("content-counters", d("content", `counters(c, ".")`))
	add("content-counters-style", d("content", `counters(c, "-", lower-alpha)`))
	add("content-counters-bad", d("content", "counters(c)"))
	add("content-attr", d("content", "attr(title)"))
	add("content-attr-empty", d("content", "attr()"))
	add("content-url", d("content", `url("images/onpay-logo.png")`))
	add("content-quotes-kw", d("content", "open-quote close-quote no-open-quote no-close-quote"))
	add("content-mixed", d("content", `"a" counter(c, upper-roman) attr(title) open-quote url(x)`))
	add("content-badfn", d("content", "foo(bar)"))
	add("content-noparen", d("content", "opener"))
	add("content-empty", d("content", ""))
	add("content-multi", d("content", `"a" "b"`))
	add("quotes-auto", d("quotes", "auto"))
	add("quotes-none", d("quotes", "none"))
	add("quotes-pairs", d("quotes", `"'" '"' "«" "»"`))
	add("quotes-odd", d("quotes", `"a" "b" "c"`))
	add("quotes-bad", d("quotes", `a b`))

	// --- transform -----------------------------------------------------------
	add("transform-none", d("transform", "none"))
	add("transform-translate", d("transform", "translate(1px, 2px)"))
	add("transform-translate1", d("transform", "translate(1px)"))
	add("transform-translatex", d("transform", "translatex(1px)"))
	add("transform-translatey", d("transform", "translatey(50%)"))
	add("transform-scale", d("transform", "scale(2, 3)"))
	add("transform-scalex", d("transform", "scalex(2)"))
	add("transform-rotate", d("transform", "rotate(45deg)"))
	add("transform-rotate-rad", d("transform", "rotate(1rad)"))
	add("transform-rotate-turn", d("transform", "rotate(0.5turn)"))
	add("transform-skew", d("transform", "skew(10deg, 20deg)"))
	add("transform-skewx", d("transform", "skewx(10grad)"))
	add("transform-multi", d("transform", "translate(1px) scale(2) rotate(3deg)"))
	add("transform-matrix", d("transform", "matrix(1, 0, 0, 1, 0, 0)"))
	add("transform-bad", d("transform", "foo(1)"))
	add("transform-overflow", d("transform", "translate(1px, 2px, 3px)"))
	add("transform-origin-xy", d("transform-origin", "left top"))
	add("transform-origin-z", d("transform-origin", "1px 2px 3px"))
	add("transform-origin-center", d("transform-origin", "center"))
	add("transform-origin-pct", d("transform-origin", "25% 75%"))

	// --- background position/size -------------------------------------------
	add("bgpos-lefttop", d("background-position", "left top"))
	add("bgpos-center", d("background-position", "center"))
	add("bgpos-rightbottom", d("background-position", "right bottom"))
	add("bgpos-pct", d("background-position", "10% 50%"))
	add("bgpos-len", d("background-position", "10px 20px"))
	add("bgpos-three", d("background-position", "left top center"))
	add("bgpos-bad", d("background-position", "left top right"))
	add("bgsize-cover", d("background-size", "cover"))
	add("bgsize-contain", d("background-size", "contain"))
	add("bgsize-auto", d("background-size", "auto"))
	add("bgsize-pair", d("background-size", "50% auto"))
	add("bgsize-neg", d("background-size", "-5px"))
	add("bgi-none", d("background-image", "none"))
	add("bgi-url", d("background-image", "url(images/onpay-logo.png)"))
	add("bgi-missing", d("background-image", "url(images/missing.png)"))
	add("bgi-absolute", d("background-image", "url(file:///etc/hosts)"))
	add("bgi-data", d("background-image", "url(data:image/png;base64,AAAA)"))
	add("bgi-nested", d("background-image", `url("a(b).png")`))

	// --- display, floats, positioning ---------------------------------------
	add("display-inline", d("display", "inline"))
	add("display-flex", d("display", "flex"))
	add("display-inline-flex", d("display", "inline-flex"))
	add("display-table-caption", d("display", "table-caption"))
	add("display-none", d("display", "none"))
	add("display-invalid", d("display", "blocky"))
	add("display-float", d("float", "left"), d("display", "inline"))
	add("display-position", d("position", "absolute"), d("display", "inline-block"))
	add("display-inline-table", d("position", "fixed"), d("display", "inline-table"))
	add("float-right", d("float", "RIGHT"))
	add("position-static", d("position", "static"))

	// --- misc properties -----------------------------------------------------
	add("opacity-half", d("opacity", "0.5"))
	add("opacity-pct", d("opacity", "50%"))
	add("opacity-clamp-high", d("opacity", "2"))
	add("opacity-clamp-low", d("opacity", "-1"))
	add("opacity-bad", d("opacity", "half"))
	add("zindex-auto", d("z-index", "auto"))
	add("zindex-neg", d("z-index", "-3"))
	add("zindex-frac", d("z-index", "3.5"))
	add("orphans-widows", d("orphans", "3"), d("widows", "4"))
	add("orphans-bad", d("orphans", "3.5"))
	add("page-break", d("page-break-before", "left"), d("page-break-after", "right"), d("page-break-inside", "avoid"))
	add("size-a4", d("size", "a4"))
	add("size-landscape", d("size", "landscape"))
	add("size-custom", d("size", "20cm 30cm"))
	add("size-custom-one", d("size", "20cm"))
	add("size-a4-landscape", d("size", "a4 landscape"))
	add("size-bad", d("size", "20cm 30cm 40cm"))
	add("size-orient-clash", d("size", "portrait 30cm 20cm"))
	add("image-resolution", d("image-resolution", "300dpi"), d("background-image-resolution", "auto"))
	add("image-resolution-bad", d("image-resolution", "fast"))
	add("clear-both", d("clear", "BOTH"))
	add("visibility-collapse", d("visibility", "collapse"))
	add("caption-side", d("caption-side", "bottom"))
	add("table-layout", d("table-layout", "fixed"))
	add("border-collapse", d("border-collapse", "collapse"))
	add("empty-cells", d("empty-cells", "hide"))
	add("unicode-bidi", d("unicode-bidi", "embed"))
	add("vertical-align-pct", d("vertical-align", "50%"))
	add("vertical-align-sub", d("vertical-align", "SUB"))
	add("clip", d("clip", "rect(1px, 2px, 3px, 4px)"))
	add("cursor", d("cursor", "wait"))
	add("voice-volume", d("volume", "loud"), d("speech-rate", "fast"), d("pitch", "high"))
	add("cue-pause", d("cue", "1s 2s"), d("pause", "1s"))
	add("dompdf-keep", d("_dompdf_keep", "yes"))
	add("aliases", d("word-wrap", "break-word"), d("_webkit-transform", "rotate(1deg)"), d("_dompdf_image_resolution", "96dpi"))

	// --- invalid and quirky values -------------------------------------------
	add("unknown-prop", d("marin-top", "1px"), d("frobnicate", "yes"))
	add("unknown-uppercase", d("COLOR", "red"), d("Color", "blue"))
	add("custom-uppercase", d("--MyVar", "Red"), d("color", "var(--MyVar)"))
	add("custom-hyphens", d("--x-y-z", "1"), d("margin-top", "var(--x-y-z)"))
	add("empty-value", d("color", ""), d("margin", ""), d("display", ""))
	add("value-whitespace", d("color", "   "), d("margin", "\t1px\n"))
	add("value-inner-space", d("margin", "  1px   2px  "))
	add("value-tabs", d("font-family", "Arial,\tTimes"))
	add("value-semicolon-escape", d("content", `"a\;b"`))
	add("value-colon", d("background-image", "url(http://x/y.png?a=b:c)"))
	add("value-braces", d("content", `"{x}"`))
	add("value-newline", d("content", "\"a\nb\""))
	add("no-value", d("colorred", "x"))
	add("important-basic", di("color", "red"))
	add("important-case", d("color", "red !IMPORTANT"))
	add("important-nobang", d("color", "red important"))
	add("important-space", d("color", "red! important"))
	add("important-both", di("color", "red"), di("margin", "1px"))
	add("important-custom", di("--x", "red"), d("color", "var(--x)"))

	// --- inheritance and merge ----------------------------------------------
	addParent("inherit-color-size",
		[]decl{d("color", "red"), d("font-size", "20px"), d("line-height", "2")},
		d("margin-top", "1em"))
	addParent("inherit-keyword",
		[]decl{d("color", "blue"), d("font-size", "16px"), d("font-weight", "bold")},
		d("color", "inherit"), d("font-size", "inherit"), d("font-weight", "inherit"))
	addParent("inherit-unset",
		[]decl{d("color", "blue"), d("width", "100px")},
		d("color", "unset"), d("width", "unset"))
	addParent("inherit-em-chain",
		[]decl{d("font-size", "20px")},
		d("font-size", "2em"), d("margin", "1em"))
	addParent("inherit-relative",
		[]decl{d("font-size", "20px"), d("font-weight", "bold"), d("line-height", "3")},
		d("font-size", "larger"), d("font-weight", "bolder"), d("font-size", "smaller"))
	addParent("inherit-custom",
		[]decl{d("--x", "red"), d("color", "green")},
		d("color", "var(--x)"))
	addParent("inherit-currentcolor",
		[]decl{d("color", "red")},
		d("border-color", "currentcolor"), d("color", "currentcolor"))
	addParent("inherit-noparent-color",
		[]decl{},
		d("color", "inherit"), d("border-color", "currentcolor"))
	addParent("inherit-quotes-font",
		[]decl{d("quotes", `"«" "»"`), d("font-family", "Courier")},
		d("quotes", "inherit"), d("font-family", "inherit"))
	addMerge("merge-important",
		[][]decl{{di("color", "red")}},
		d("color", "blue"))
	addMerge("merge-order",
		[][]decl{{d("color", "red")}, {d("color", "blue")}},
		d("margin", "1px"))
	addMerge("merge-important-loses",
		[][]decl{{di("color", "red")}, {d("color", "blue")}},
		d("font-size", "12px"))
	addMerge("merge-shorthand-longhand",
		[][]decl{{d("margin", "1px")}},
		d("margin-top", "5px"))
	addMerge("merge-custom",
		[][]decl{{d("--x", "red")}},
		d("color", "var(--x)"))

	// --- rem units and the tree-root cache quirk ----------------------------
	addRem := func(name, remRoot string, parent []decl, decls ...decl) {
		jobs = append(jobs, job{Name: "crafted/" + name, Type: "style", Base: "fixtures", RemRoot: remRoot, Parent: parent, Decls: decls})
	}
	addRem("rem-none", "", nil, d("width", "2rem"), d("font-size", "20px"))
	addRem("rem-self", "self", nil, d("width", "2rem"), d("font-size", "20px"))
	addRem("rem-parent", "parent", []decl{d("font-size", "20px")}, d("width", "2rem"), d("margin-top", "3rem"))
	addRem("rem-self-em", "self", nil, d("font-size", "2em"), d("width", "2rem"))
	addRem("rem-cached", "parent", []decl{d("font-size", "30px")}, d("width", "5rem"))
	addRem("rem-cached-reuse", "", nil, d("width", "5rem"))
	addRem("rem-cache-key", "self", nil, d("font-size", "12px"), d("height", "7rem"))

	// --- attribute translation ----------------------------------------------
	attrHTML := []struct{ name, html string }{
		{"img-basic", `<html><body><img src="a.png" width="100" height="50%" border="2" hspace="3" vspace="4" align="left"></body></html>`},
		{"img-width-pct", `<img width="50%" height="20">`},
		{"img-width-zero", `<img width="0" height="0">`},
		{"img-width-bad", `<img width="abc" align="middle">`},
		{"table-full", `<table border="2" cellpadding="3" cellspacing="0" bgcolor="#ffffff" width="100%" align="center"><tr><td>a</td><td>b</td></tr></table>`},
		{"table-rules", `<table rules="all" frame="box"><thead><tr><th>h</th></tr></thead><tbody><tr><td>x</td></tr></tbody></table>`},
		{"table-rules-rows", `<table rules="rows"><tr><td>x</td></tr></table>`},
		{"table-rules-groups", `<table rules="groups"><tr><td>x</td></tr></table>`},
		{"table-cellspacing", `<table cellspacing="5"><tr><td>x</td></tr></table>`},
		{"table-align-rows", `<table><tr align="right" valign="top" bgcolor="ff0000"><td>c</td></tr></table>`},
		{"hr-align", `<hr align="left" width="50%" size="5" noshade>`},
		{"hr-align-center", `<hr align="center">`},
		{"hr-align-bad", `<hr align="zigzag">`},
		{"input-size", `<input type="text" size="30"><input type="password" size="10"><input size="20"><input type="checkbox" size="5">`},
		{"input-size-zero", `<input size="0">`},
		{"font-size", `<font size="7">x</font><font size="+1">y</font><font size="-2">z</font><font size="abc">w</font>`},
		{"basefont-chain", `<basefont size="4"><font size="+1">a</font><font size="+2">b</font><font size="1">c</font>`},
		{"font-face-color", `<font color="ff0000" face="Courier">x</font><font color="#00ff00">y</font><basefont color="0000ff">`},
		{"body-link", `<html><body text="ff0000" link="00ff00" bgcolor="ffffff" background="a.png"><a href="#">l</a><p>t</p><a href="#">m</a></body></html>`},
		{"lists", `<ol start="5" type="a"><li type="I">x</li><li value="9">y</li></ol><ul type="square"><li>z</li></ul>`},
		{"div-p-align", `<div align="right">a</div><p align="center">b</p><h1 align="left">c</h1>`},
		{"br-clear", `<br clear="all">`},
		{"td-attrs", `<table><tr><td align="right" valign="bottom" nowrap width="50" height="20" bgcolor="00ff00">x</td></tr></table>`},
		{"dl-compact", `<dl compact><dt>a</dt><dd>b</dd></dl><menu compact>x</menu><dir compact>y</dir>`},
		{"pre-width", `<pre width="80">x</pre>`},
		{"style-attr", `<p style="color: red" align="center">x</p><img style="margin:0" width="10">`},
		{"img-border-pct", `<img border="2.5">`},
		{"font-size-plus", `<font size="+3">a</font><font size="+5">b</font>`},
		{"table-nested", `<table cellpadding="1"><tr><td><table><tr><td>inner</td></tr></table></td></tr></table>`},
		{"weird-attrs", `<img ALIGN="left" WIDTH="1x"><img width="5 6">`},
	}
	for _, a := range attrHTML {
		path := filepath.Join(tmp, "attr-"+a.name+".html")
		if err := os.WriteFile(path, []byte(a.html), 0o644); err != nil {
			panic(err)
		}
		jobs = append(jobs, job{Name: "crafted/attr/" + a.name, Type: "attr", HTML: path})
	}

	return jobs
}
