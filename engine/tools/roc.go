package tools

import (
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/reihooneh/voxelry/engine/core"
	"github.com/reihooneh/voxelry/engine/num"
)

var countsRe = regexp.MustCompile(`^\s*\d{1,6}(\s*,\s*\d{1,6}){1,11}\s*/\s*\d{1,6}(\s*,\s*\d{1,6}){1,11}\s*$`)

// parseCounts reads "n1,n2,…/a1,a2,…" (normal / abnormal counts per rating
// category, lowest suspicion first).
func parseCounts(s string) ([]float64, []float64, error) {
	if len(s) > 200 || !countsRe.MatchString(s) {
		return nil, nil, core.InputError("counts", "use the form 33,6,6,11,2 / 3,2,2,11,33 (2–12 categories, whole numbers)")
	}
	parts := strings.Split(s, "/")
	conv := func(p string) ([]float64, float64) {
		var out []float64
		tot := 0.0
		for _, f := range strings.Split(p, ",") {
			x, _ := strconv.Atoi(strings.TrimSpace(f))
			out = append(out, float64(x))
			tot += float64(x)
		}
		return out, tot
	}
	nn, tn := conv(parts[0])
	ab, ta := conv(parts[1])
	if len(nn) != len(ab) {
		return nil, nil, core.InputError("counts", "both groups need the same number of categories")
	}
	if tn < 1 || ta < 1 || tn+ta > 1e6 {
		return nil, nil, core.InputError("counts", "each group needs at least one case (and at most a million in total)")
	}
	return nn, ab, nil
}

// empiricalAUC returns the trapezoidal AUC (= Mann–Whitney with ties ½),
// the Hanley–McNeil SE and the DeLong SE for ordinal ratings.
func empiricalAUC(nn, ab []float64) (auc, seHM, seDL float64) {
	N, A := 0.0, 0.0
	for i := range nn {
		N += nn[i]
		A += ab[i]
	}
	// Placement values: for an abnormal case in category k, the fraction of
	// normals it beats (ties ½); for a normal in k, the fraction of
	// abnormals that beat it.
	below := 0.0
	for k := range nn {
		auc += ab[k] * (below + 0.5*nn[k])
		below += nn[k]
	}
	auc /= N * A
	var v10, v01 []float64
	belowN := 0.0
	for k := range nn {
		p := (belowN + 0.5*nn[k]) / N
		for c := 0; c < int(ab[k]); c++ {
			v10 = append(v10, p)
		}
		belowN += nn[k]
	}
	aboveA := 0.0
	for k := len(ab) - 1; k >= 0; k-- {
		p := (aboveA + 0.5*ab[k]) / A
		for c := 0; c < int(nn[k]); c++ {
			v01 = append(v01, p)
		}
		aboveA += ab[k]
	}
	_, s10 := num.MeanSD(v10)
	_, s01 := num.MeanSD(v01)
	seDL = math.Sqrt(s10*s10/A + s01*s01/N)
	q1 := auc / (2 - auc)
	q2 := 2 * auc * auc / (1 + auc)
	seHM = math.Sqrt((auc*(1-auc) + (A-1)*(q1-auc*auc) + (N-1)*(q2-auc*auc)) / (A * N))
	return
}

// binormalFit returns the maximum-likelihood (a, b) and Az with its SE
// (Dorfman–Alf), parameterising thresholds as z₁ plus positive increments.
func binormalFit(nn, ab []float64) (a, b, az, se float64, ok bool) {
	K := len(nn)
	unpack := func(p []float64) (float64, float64, []float64) {
		z := make([]float64, K-1)
		z[0] = p[2]
		for i := 1; i < K-1; i++ {
			z[i] = z[i-1] + math.Exp(p[2+i])
		}
		return p[0], math.Exp(p[1]), z
	}
	nll := func(p []float64) float64 {
		a, b, z := unpack(p)
		ll := 0.0
		prevN, prevA := 0.0, 0.0
		for k := 0; k < K; k++ {
			cn, ca := 1.0, 1.0
			if k < K-1 {
				cn = num.NormCDF(z[k])
				ca = num.NormCDF(b*z[k] - a)
			}
			pn := math.Max(cn-prevN, 1e-300)
			pa := math.Max(ca-prevA, 1e-300)
			ll += nn[k]*math.Log(pn) + ab[k]*math.Log(pa)
			prevN, prevA = cn, ca
		}
		return -ll
	}
	// Start thresholds at the normals' empirical quantiles.
	p0 := make([]float64, K+1)
	p0[0], p0[1] = 1, 0
	N := 0.0
	for _, x := range nn {
		N += x
	}
	zs := make([]float64, K-1)
	cum := 0.0
	for k := 0; k < K-1; k++ {
		cum += nn[k]
		zs[k] = num.NormInv(math.Min(math.Max((cum+0.5)/(N+1), 0.02), 0.98))
	}
	p0[2] = zs[0]
	for k := 1; k < K-1; k++ {
		p0[2+k] = math.Log(math.Max(zs[k]-zs[k-1], 0.05))
	}
	best, fbest := p0, nll(p0)
	for restart := 0; restart < 4; restart++ {
		x, fx := num.NelderMead(nll, best, 0.4, 4000)
		if fx < fbest-1e-9 || restart == 0 {
			best, fbest = x, fx
		}
	}
	a, b, _ = unpack(best)
	az = num.NormCDF(a / math.Sqrt(1+b*b))
	// Delta-method SE of Az from the observed information.
	H := num.Hessian(nll, best, 1e-4)
	cov, err := num.Invert(H, len(best))
	if err != nil {
		return a, b, az, math.NaN(), true
	}
	d := a / math.Sqrt(1+b*b)
	g0 := num.NormPDF(d) / math.Sqrt(1+b*b)
	g1 := num.NormPDF(d) * (-a * b * b / math.Pow(1+b*b, 1.5)) // ∂/∂ln b
	v := g0*g0*cov[0] + 2*g0*g1*cov[1] + g1*g1*cov[len(best)+1]
	return a, b, az, math.Sqrt(math.Max(v, 0)), true
}

func init() {
	core.Register(&core.Tool{
		ID: "roc", Category: "Image quality", Title: "Reader study: ROC analysis",
		Problem:   "How well can readers tell diseased from healthy cases on these images, and how sure are we of that number?",
		Technique: "Empirical ROC with trapezoidal AUC (Mann–Whitney), Hanley–McNeil and DeLong standard errors, Dorfman–Alf binormal maximum likelihood",
		Keywords:  []string{"roc", "auc", "observer study", "reader study", "sensitivity", "specificity", "binormal", "dorfman alf", "delong", "diagnostic accuracy"},
		Params: []core.Param{
			choice("mode", "Data", "counts", "counts", "Enter rating counts", "simulate", "Simulate a binormal reader"),
			{Key: "counts", Label: "Counts per rating: normal / abnormal", Kind: core.Text, Default: "33,6,6,11,2 / 3,2,2,11,33", MaxLen: 200, Help: "Lowest suspicion first. Default: Hanley & McNeil's CT data (1982)."},
			number("a", "Binormal a (separation)", "", 0, 4, 0.05, "1.5", ""),
			number("b", "Binormal b (SD ratio)", "", 0.3, 3, 0.05, "1", ""),
			integer("nnormal", "Normal cases", "", 5, 5000, "60", ""),
			integer("nabnormal", "Abnormal cases", "", 5, 5000, "60", ""),
			seedParam(),
		},
		Presets: []core.Preset{
			{Name: "Hanley & McNeil CT study", Values: vals("mode", "counts", "counts", "33,6,6,11,2 / 3,2,2,11,33")},
			{Name: "Simulated strong reader", Values: vals("mode", "simulate", "a", "2", "b", "1", "nnormal", "100", "nabnormal", "100")},
			{Name: "Simulated small study", Values: vals("mode", "simulate", "a", "1.2", "b", "0.8", "nnormal", "20", "nabnormal", "20")},
		},
		Method: "Ratings 1…K (higher = more suspicious). Each cut-off gives one (FPF, TPF) point. The trapezoidal AUC equals the Mann–Whitney statistic P(abnormal rated higher) + ½P(tie). SE: Hanley–McNeil's formula with Q₁ = A/(2 − A), Q₂ = 2A²/(1 + A), and DeLong's placement-value variance. Binormal model (Dorfman–Alf): latent scores N(0,1) for normals and N(a/b, 1/b²) for abnormals with K − 1 thresholds, fitted by maximum likelihood (Nelder–Mead on a re-parameterised, ordered threshold set); Az = Φ(a/√(1 + b²)), SE by the delta method on the inverse observed information.",
		References: []string{
			"Hanley J.A. & McNeil B.J., Radiology 143 (1982) 29 — AUC and its SE (source of the default data)",
			"DeLong E.R., DeLong D.M., Clarke-Pearson D.L., Biometrics 44 (1988) 837",
			"Dorfman D.D. & Alf E., J. Math. Psychol. 6 (1969) 487 — binormal maximum likelihood",
			"Metz C.E., Semin. Nucl. Med. 8 (1978) 283 — ROC methodology in radiology",
		},
		Limits: []string{
			"One reader and one modality: multi-reader multi-case (MRMC) variance needs Dorfman–Berbaum–Metz or Obuchowski–Rockette methods.",
			"The trapezoidal AUC underestimates the smooth curve when few categories are used.",
			"Binormal fits can be 'improper' (hooks) when b differs a lot from 1.",
		},
		Run: runROC,
	})
}

func runROC(v core.Values) (*core.Result, error) {
	var nn, ab []float64
	if v.Str("mode") == "simulate" {
		a, b := v.Num("a"), v.Num("b")
		r := num.NewRand(uint64(v.Int("seed")))
		th := []float64{-0.5, 0.25, 1.0, 1.75} // 5 categories on the normal-score axis
		nn, ab = make([]float64, 5), make([]float64, 5)
		cat := func(x float64) int {
			k := 0
			for k < len(th) && x > th[k] {
				k++
			}
			return k
		}
		for i := 0; i < v.Int("nnormal"); i++ {
			nn[cat(r.Norm())]++
		}
		for i := 0; i < v.Int("nabnormal"); i++ {
			ab[cat(a/b+r.Norm()/b)]++
		}
	} else {
		var err error
		nn, ab, err = parseCounts(v.Str("counts"))
		if err != nil {
			return nil, err
		}
	}
	N, A := 0.0, 0.0
	for i := range nn {
		N += nn[i]
		A += ab[i]
	}
	auc, seHM, seDL := empiricalAUC(nn, ab)
	ba, bb, az, azse, _ := binormalFit(nn, ab)
	// Empirical operating points.
	fx := []float64{0}
	fy := []float64{0}
	tbl := core.Table{Title: "Operating points (call positive if rating ≥ k)", Columns: []string{"Cut-off k", "Normals", "Abnormals", "FPF (1 − specificity)", "TPF (sensitivity)"}}
	cn, ca := 0.0, 0.0
	K := len(nn)
	for k := K - 1; k >= 0; k-- {
		cn += nn[k]
		ca += ab[k]
		fx = append(fx, cn/N)
		fy = append(fy, ca/A)
		tbl.Rows = append(tbl.Rows, []string{itoa(k + 1), core.F(nn[k], 4), core.F(ab[k], 4), core.F(cn/N, 3), core.F(ca/A, 3)})
	}
	// Fitted binormal curve: TPF = Φ(a + b·Φ⁻¹(FPF)).
	cx := core.Linspace(0.0005, 0.9995, 120)
	cy := make([]float64, len(cx))
	for i, x := range cx {
		cy[i] = num.NormCDF(ba + bb*num.NormInv(x))
	}
	cx = append([]float64{0}, append(cx, 1)...)
	cy = append([]float64{0}, append(cy, 1)...)
	res := &core.Result{
		Headline: sf("AUC = %s (95%% CI %s–%s) from %s normal and %s abnormal cases; the binormal fit gives Az = %s.",
			core.F(auc, 3), core.F(auc-1.96*seDL, 3), core.F(math.Min(auc+1.96*seDL, 1), 3), core.F(N, 4), core.F(A, 4), core.F(az, 3)),
		Stats: []core.Stat{
			stat("Empirical AUC", auc, 4, ""),
			stat("SE (Hanley–McNeil)", seHM, 3, ""),
			stat("SE (DeLong)", seDL, 3, ""),
			stat("Binormal a", ba, 3, ""),
			stat("Binormal b", bb, 3, ""),
			stat("Binormal Az", az, 4, ""),
			stat("SE of Az", azse, 3, ""),
		},
		Tables: []core.Table{tbl},
		Charts: []core.Chart{{ID: "roc", Title: "ROC curve", XLabel: "False-positive fraction", YLabel: "True-positive fraction",
			Series: []core.Series{
				{Name: "Empirical", X: fx, Y: fy, Points: true},
				{Name: "Binormal fit", X: cx, Y: cy},
				{Name: "Chance", X: []float64{0, 1}, Y: []float64{0, 1}, Dashed: true},
			}}},
	}
	if v.Str("mode") == "simulate" {
		truth := num.NormCDF(v.Num("a") / math.Sqrt(1+v.Num("b")*v.Num("b")))
		res.Stats = append(res.Stats, stat("True Az of the simulated reader", truth, 4, ""))
	}
	res.Steps = []string{
		sf("Counts per category (normal / abnormal): %s / %s.", joinF(nn), joinF(ab)),
		sf("Sweep the cut-off from the most to the least suspicious category to get %d operating points.", K),
		sf("Trapezoidal AUC = Σ abnormals × (normals below + ½ normals tied) / (N·A) = %s.", core.F(auc, 4)),
		sf("Hanley–McNeil: Q₁ = %s, Q₂ = %s → SE %s; DeLong placement values → SE %s.", core.F(auc/(2-auc), 4), core.F(2*auc*auc/(1+auc), 4), core.F(seHM, 3), core.F(seDL, 3)),
		sf("Binormal ML (Nelder–Mead over a, ln b and %d ordered thresholds): a = %s, b = %s, Az = Φ(a/√(1+b²)) = %s ± %s.", K-1, core.F(ba, 3), core.F(bb, 3), core.F(az, 4), core.F(azse, 3)),
	}
	res.Next = []core.Link{{Tool: "nps", Label: "Look at the noise that limits detection", Values: vals()}}
	return res, nil
}

func joinF(x []float64) string {
	s := make([]string, len(x))
	for i, v := range x {
		s[i] = core.F(v, 6)
	}
	return strings.Join(s, ",")
}
