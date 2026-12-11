package tools

import (
	"math"
	"testing"

	"github.com/reihooneh/voxelry/engine/mri"
	"github.com/reihooneh/voxelry/engine/num"
)

func TestBlochSpinEchoMatchesT2(t *testing.T) {
	r := run(t, "bloch", "seq", "spinecho", "t1", "900", "t2", "80", "t2s", "30", "te", "60")
	near(t, "echo amplitude", statVal(t, r, "Echo amplitude"), math.Exp(-60.0/80), 0.01)
}

func TestBlochInversionMatchesFormula(t *testing.T) {
	r := run(t, "bloch", "seq", "inversion", "t1", "884", "t2", "72", "t2s", "55", "ti", "400")
	near(t, "Mz at TI", statVal(t, r, "Mz at TI"), 1-2*math.Exp(-400.0/884), 1e-3)
}

func TestBlochFIDDecaysWithT2Star(t *testing.T) {
	r := run(t, "bloch", "seq", "fid", "flip", "90", "t2", "80", "t2s", "30")
	near(t, "FID at T2*", statVal(t, r, "Signal at T2*"), math.Exp(-1), 0.02)
}

func TestBlochTrainReachesErnst(t *testing.T) {
	r := run(t, "bloch", "seq", "train", "t1", "900", "tr", "20", "flip", "12")
	near(t, "steady state", statVal(t, r, "Steady-state signal"), mri.SpoiledGRE(1, 900, 1e12, 20, 0, 12), 0.002)
	near(t, "Ernst angle", statVal(t, r, "Ernst angle"), math.Acos(math.Exp(-20.0/900))*180/math.Pi, 0.01)
}

func TestBlochRejectsImpossibleRelaxation(t *testing.T) {
	tool, _ := toolByID("bloch")
	if _, err := tool.Execute(vals("t2", "100", "t2s", "200"), limitsServer, true); err == nil {
		t.Fatal("T2* > T2 must be rejected")
	}
}

func TestMRContrastNullPoint(t *testing.T) {
	r := run(t, "mrcontrast", "seq", "ir", "a", "lesion", "b", "csf", "tr", "9000", "te", "100")
	ti := statVal(t, r, "Null TI for B")
	near(t, "CSF null", mri.InversionRecovery(1, 4000, 2000, 9000, ti, 100), 0, 2e-3)
}

// The refined spin-echo optimum must be at least as good as a brute-force
// fine grid (within 0.5%).
func TestMRContrastSEOptimumBeatsBruteForce(t *testing.T) {
	r := run(t, "mrcontrast", "seq", "se", "a", "wm", "b", "gm", "field", "1.5")
	got := statVal(t, r, "Contrast efficiency")
	best := 0.0
	for tr := 100.0; tr <= 8000; tr *= 1.01 {
		for te := 5.0; te <= 250; te += 0.5 {
			e := math.Abs(mri.SpinEcho(0.69, 884, 72, tr, te)-mri.SpinEcho(0.80, 1124, 95, tr, te)) / math.Sqrt(tr/1000)
			best = math.Max(best, e)
		}
	}
	if got < best*0.995 {
		t.Fatalf("optimiser %v below brute force %v", got, best)
	}
}

func TestKSpaceFullSamplingIsExact(t *testing.T) {
	r := run(t, "kspace", "pattern", "full", "n", "64")
	near(t, "full-sampling error", statVal(t, r, "Normalised RMSE"), 0, 1e-6)
	near(t, "Gibbs overshoot", statVal(t, r, "Gibbs overshoot (1D step, theory ≈ 8.95%)"), 8.95, 1.0)
}

// Keeping even ky lines must equal the average of the image and its copy
// shifted by N/2 rows (the fold-over identity).
func TestKSpaceUndersamplingFoldOver(t *testing.T) {
	n := 64
	img := kspaceObject(n)
	k := make([]complex128, n*n)
	for i, x := range img {
		k[i] = complex(x, 0)
	}
	num.FFT2(k, n, false)
	for y := 1; y < n; y += 2 {
		for x := 0; x < n; x++ {
			k[y*n+x] = 0
		}
	}
	num.FFT2(k, n, true)
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			want := 0.5 * (img[y*n+x] + img[((y+n/2)%n)*n+x])
			if math.Abs(real(k[y*n+x])-want) > 1e-9 {
				t.Fatalf("fold-over identity fails at (%d,%d)", x, y)
			}
		}
	}
	r := run(t, "kspace", "pattern", "undersample", "r", "2", "n", "64")
	near(t, "R=2 saving", statVal(t, r, "Scan-time saving"), 2, 1e-9)
}

func TestRelaxometryRecoversTruth(t *testing.T) {
	r := run(t, "relaxometry", "mode", "t1", "t1", "884", "snr", "2000", "trials", "0")
	near(t, "T1 at very high SNR", statVal(t, r, "Estimate"), 884, 3)
	r = run(t, "relaxometry", "mode", "t2", "t2", "44", "tmax", "200", "points", "16", "snr", "2000", "trials", "0")
	near(t, "T2 at very high SNR", statVal(t, r, "Estimate"), 44, 0.2)
}

func TestRelaxometryIntervalsCover(t *testing.T) {
	r := run(t, "relaxometry", "mode", "t2", "t2", "80", "tmax", "300", "points", "12", "snr", "100", "trials", "300")
	if c := statVal(t, r, "95% CI coverage"); c < 88 || c > 99.5 {
		t.Fatalf("coverage %v%% far from 95%%", c)
	}
	lo := run(t, "relaxometry", "mode", "t2", "t2", "80", "tmax", "300", "points", "12", "snr", "25", "trials", "0", "seed", "3")
	hi := run(t, "relaxometry", "mode", "t2", "t2", "80", "tmax", "300", "points", "12", "snr", "100", "trials", "0", "seed", "3")
	ratio := statVal(t, lo, "Standard error") / statVal(t, hi, "Standard error")
	if ratio < 2.5 || ratio > 6 {
		t.Fatalf("4× SNR should cut the SE about 4×, got %v", ratio)
	}
}
