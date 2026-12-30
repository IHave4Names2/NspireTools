package main

import (
	"fmt"
	"strings"
)

// Token codes are hi<<8|lo; one-byte tokens have hi == 0.
type Tok uint16

var tokName = map[Tok]string{}

func reg(base int, list string) {
	for i, n := range strings.Split(list, "|") {
		if n == "BAR" {
			n = "|"
		}
		if n != "" {
			tokName[Tok(base+i)] = n
		}
	}
}

func init() {
	reg(0x01, "►DMS|►Dec|►Frac|→|Boxplot|[|]|{|}|ʳ|°|⁻¹|²|ᵀ|³")
	reg(0x10, "(|)|round(|pxl-Test(|augment(|rowSwap(|row+(|*row(|*row+(|max(|min(|R►Pr(|R►Pθ(|P►Rx(|P►Ry(|median(")
	reg(0x20, "randM(|mean(|solve(|seq(|fnInt(|nDeriv(||fMin(|fMax(| |\"|,|i|!|CubicReg |QuartReg ")
	reg(0x30, "0|1|2|3|4|5|6|7|8|9|.|ᴇ| or | xor |:|\n")
	reg(0x40, " and |A|B|C|D|E|F|G|H|I|J|K|L|M|N|O|P|Q|R|S|T|U|V|W|X|Y|Z|θ||||prgm")
	reg(0x64, "Radian|Degree|Normal|Sci|Eng|Float|=|<|>|≤|≥|≠")
	reg(0x70, "+|-|Ans|Fix |Horiz|Full|Func|Param|Polar|Seq|IndpntAuto|IndpntAsk|DependAuto|DependAsk||□")
	reg(0x80, "+|·|*|/|Trace|ClrDraw|ZStandard|ZTrig|ZBox|Zoom In|Zoom Out|ZSquare|ZInteger|ZPrevious|ZDecimal|ZoomStat")
	reg(0x90, "ZoomRcl|PrintScreen|ZoomSto|Text(| nPr | nCr |FnOn |FnOff |StorePic |RecallPic |StoreGDB |RecallGDB |Line(|Vertical |Pt-On(|Pt-Off(")
	reg(0xA0, "Pt-Change(|Pxl-On(|Pxl-Off(|Pxl-Change(|Shade(|Circle(|Horizontal |Tangent(|DrawInv |DrawF ||rand|π|getKey|'|?")
	reg(0xB0, "⁻|int(|abs(|det(|identity(|dim(|sum(|prod(|not(|iPart(|fPart(||√(|³√(|ln(|e^(")
	reg(0xC0, "log(|10^(|sin(|sin⁻¹(|cos(|cos⁻¹(|tan(|tan⁻¹(|sinh(|sinh⁻¹(|cosh(|cosh⁻¹(|tanh(|tanh⁻¹(|If |Then")
	reg(0xD0, "Else|While |Repeat |For(|End|Return|Lbl |Goto |Pause |Stop|IS>(|DS<(|Input |Prompt |Disp |DispGraph")
	reg(0xE0, "Output(|ClrHome|Fill(|SortA(|SortD(|DispTable|Menu(|Send(|Get(|PlotsOn |PlotsOff ||Plot1(|Plot2(|Plot3(|")
	tokName[0xEB] = "∟"
	reg(0xF0, "^|×√|1-Var Stats |2-Var Stats |LinReg(a+bx) |ExpReg |LnReg |PwrReg |Med-Med |QuadReg |ClrList |ClrTable|Histogram|xyLine|Scatter|LinReg(ax+b) ")

	reg(0x5C00, "[A]|[B]|[C]|[D]|[E]|[F]|[G]|[H]|[I]|[J]")
	reg(0x5D00, "L1|L2|L3|L4|L5|L6")
	reg(0x5E10, "Y1|Y2|Y3|Y4|Y5|Y6|Y7|Y8|Y9|Y0")
	reg(0x5E20, "X1T|Y1T|X2T|Y2T|X3T|Y3T|X4T|Y4T|X5T|Y5T|X6T|Y6T")
	reg(0x5E40, "r1|r2|r3|r4|r5|r6")
	reg(0x5E80, "u|v|w")
	reg(0x6000, "Pic1|Pic2|Pic3|Pic4|Pic5|Pic6|Pic7|Pic8|Pic9|Pic0")
	reg(0x6100, "GDB1|GDB2|GDB3|GDB4|GDB5|GDB6|GDB7|GDB8|GDB9|GDB0")
	reg(0x6201, "RegEQ|n|x̄|Σx|Σx²|Sx|σx|minX|maxX|minY|maxY|ȳ|Σy|Σy²|Sy|σy|Σxy|r|Med|Q1|Q3|a|b|c|d|e")
	reg(0x6300, "ZXscl|ZYscl|Xscl|Yscl|u(nMin)|v(nMin)|Un-1|Vn-1|Zu(nMin)|Zv(nMin)|Xmin|Xmax|Ymin|Ymax|Tmin|Tmax|θmin|θmax|ZXmin|ZXmax|ZYmin|ZYmax|Zθmin|Zθmax|ZTmin|ZTmax|TblStart|PlotStart|ZPlotStart|nMax|ZnMax|nMin|ZnMin|ΔTbl|Tstep|θstep|ZTstep|Zθstep|ΔX|ΔY|XFact|YFact|TblInput|N|I%|PV|PMT|FV|P/Y|C/Y|w(nMin)|Zw(nMin)|PlotStep|ZPlotStep|Xres|ZXres")
	reg(0x7E00, "Sequential|Simul|PolarGC|RectGC|CoordOn|CoordOff|Connected|Dot|AxesOn |AxesOff|GridOn |GridOff|LabelOn|LabelOff|Web|Time|uvAxes|vwAxes|uwAxes")
	reg(0xAA00, "Str1|Str2|Str3|Str4|Str5|Str6|Str7|Str8|Str9|Str0")

	reg(0xBB00, "npv(|irr(|bal(|ΣPrn(|ΣInt(|►Nom(|►Eff(|dbd(|lcm(|gcd(|randInt(|randBin(|sub(|stdDev(|variance(|inString(")
	reg(0xBB10, "normalcdf(|invNorm(|tcdf(|χ²cdf(|Fcdf(|binompdf(|binomcdf(|poissonpdf(|poissoncdf(|geometpdf(|geometcdf(|normalpdf(|tpdf(|χ²pdf(|Fpdf(|randNorm(")
	reg(0xBB20, "tvm_Pmt|tvm_I%|tvm_PV|tvm_N|tvm_FV|conj(|real(|imag(|angle(|cumSum(|expr(|length(|ΔList(|ref(|rref(|►Rect")
	reg(0xBB30, "►Polar|e|SinReg |Logistic |LinRegTTest |ShadeNorm(|Shade_t(|Shadeχ²(|ShadeF(|Matr►list(|List►matr(|Z-Test(|T-Test |2-SampZTest(|1-PropZTest(|2-PropZTest(")
	reg(0xBB40, "χ²-Test(|ZInterval |2-SampZInt(|1-PropZInt(|2-PropZInt(|GraphStyle(|2-SampTTest |2-SampFTest |TInterval |2-SampTInt |SetUpEditor |Pmt_End|Pmt_Bgn|Real|re^θi|a+bi")
	reg(0xBB50, "ExprOn|ExprOff|ClrAllLists|GetCalc(|DelVar |Equ►String(|String►Equ(|Clear Entries|Select(|ANOVA(|ModBoxplot|NormProbPlot")
	reg(0xBB64, "G-T|ZoomFit|DiagnosticOn|DiagnosticOff|Archive |UnArchive |Asm(|AsmComp(|AsmPrgm")
	reg(0xBB6E, "Á|À|Â|Ä|á|à|â|ä|É|È|Ê|Ë|é|è|ê|ë||Ì|Î|Ï|í|ì|î|ï|Ó|Ò|Ô|Ö|ó|ò|ô|ö|Ú|Ù|Û|Ü|ú|ù|û|ü|Ç|ç|Ñ|ñ|'|`|¨|¿|¡|α|β|γ|Δ|δ|ε|λ|μ|π|ρ|Σ||Φ|Ω|p|χ|F|a|b|c|d|e|f|g|h|i|j|k||l|m|n|o|p|q|r|s|t|u|v|w|x|y|z|σ|τ|Í|GarbageCollect|~|")
	reg(0xBBD1, "@|#|$|&|`|;|\\|BAR|_|%|…|∠|ß|ˣ|T|0|1|2|3|4|5|6|7|8|9|10|←|→|↑|↓||×|∫|↑|↓|√|=")

	reg(0xEF00, "setDate(|setTime(|checkTmr(|setDtFmt(|setTmFmt(|timeCnv(|dayOfWk(|getDtStr(|getTmStr(|getDate|getTime|startTmr|getDtFmt|getTmFmt|isClockOn|ClockOff|ClockOn|OpenLib(|ExecLib |invT(|χ²GOF-Test(|LinRegTInt |Manual-Fit |ZQuadrant1|ZFrac1/2|ZFrac1/3|ZFrac1/4|ZFrac1/5|ZFrac1/8|ZFrac1/10|/|/")
	reg(0xEF2E, "/|/|►n/d|►F◄►D|remainder(|Σ(|logBASE(|randIntNoRep(||MATHPRINT|CLASSIC|n/d|Un/d|AUTO|DEC|FRAC||STATWIZARD ON|STATWIZARD OFF")
	reg(0xEF41, "BLUE|RED|BLACK|MAGENTA|GREEN|ORANGE|BROWN|NAVY|LTBLUE|YELLOW|WHITE|LTGRAY|MEDGRAY|GRAY|DARKGRAY|Image1|Image2|Image3|Image4|Image5|Image6|Image7|Image8|Image9|Image0|Gridline |BackgroundOn |BackgroundOff|GraphColor(||TextColor(|Asm84CPrgm||DetectAsymOn|DetectAsymOff|BorderColor ")
	delete(tokName, 0xEF64-0)
	reg(0xEF5A, "GridLine |BackgroundOn ")
	for c := 0xEF5C; c <= 0xEF6C; c++ {
		delete(tokName, Tok(c))
	}
	reg(0xEF64, "BackgroundOff|GraphColor(||TextColor(|Asm84CPrgm||DetectAsymOn|DetectAsymOff|BorderColor ")
	reg(0xEF96, "eval(|toString(")
}

func isPrefix(b byte) bool {
	switch b {
	case 0x5C, 0x5D, 0x5E, 0x60, 0x61, 0x62, 0x63, 0x7E, 0xAA, 0xBB, 0xEF:
		return true
	}
	return false
}

func tokenize(b []byte) []Tok {
	var out []Tok
	for i := 0; i < len(b); i++ {
		if isPrefix(b[i]) && i+1 < len(b) {
			out = append(out, Tok(b[i])<<8|Tok(b[i+1]))
			i++
		} else {
			out = append(out, Tok(b[i]))
		}
	}
	return out
}

func (t Tok) String() string {
	if n, ok := tokName[t]; ok {
		return n
	}
	return fmt.Sprintf("?%X", uint16(t))
}

// Characters outside ASCII that the calculator-side font can draw.
var fontCode = map[rune]byte{}

func init() {
	for i, r := range []rune("θ→≤≥≠⁻²³¹πᴇ√∟°Σσ…×↑↓←αβΔμλ□·►") {
		fontCode[r] = byte(128 + i)
	}
	alias := map[rune]rune{'ʳ': 'r', 'ᵀ': 'T', '⌸': '=', '◄': '<', '¨': '"', '¿': '?', '¡': '!', 'γ': 'y', 'δ': 'd', 'ε': 'e',
		'ρ': 'p', 'Φ': 'O', 'Ω': 'O', 'χ': 'x', 'τ': 't', '∠': '<', 'ß': 'B', 'ˣ': 'x', '∫': 'S', 'ȳ': 'y',
		'Ç': 'C', 'ç': 'c', 'Ñ': 'N', 'ñ': 'n'}
	for i, s := range []string{"ÁÀÂÄ", "áàâä", "ÉÈÊË", "éèêë", "ÍÌÎÏ", "íìîï", "ÓÒÔÖ", "óòôö", "ÚÙÛÜ", "úùûü"} {
		for _, r := range s {
			alias[r] = rune("AaEeIiOoUu"[i])
		}
	}
	for r, a := range alias {
		if a < 128 {
			fontCode[r] = byte(a)
		}
	}
}

func toFont(s string) []byte {
	var out []byte
	for _, r := range s {
		if c, ok := fontCode[r]; ok {
			out = append(out, c)
		} else if r < 128 {
			out = append(out, byte(r))
		} else if r != 0x304 { // combining bar
			out = append(out, '?')
		}
	}
	return out
}

func luaBytes(b []byte) string {
	var s strings.Builder
	s.WriteByte('"')
	for _, c := range b {
		if c >= 32 && c < 127 && c != '"' && c != '\\' {
			s.WriteByte(c)
		} else {
			fmt.Fprintf(&s, "\\%03d", c)
		}
	}
	s.WriteByte('"')
	return s.String()
}

func tokBytes(ts []Tok) []byte {
	var b []byte
	for _, t := range ts {
		b = append(b, byte(t>>8), byte(t))
	}
	return b
}
