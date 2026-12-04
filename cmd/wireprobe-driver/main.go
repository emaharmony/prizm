// Command wireprobe-driver runs the Batch-10 Track-1 supervised wire probe:
// exactly ONE ChatGenerate attempt, gated by the durable budgetsup session
// ledger, printing the sanitized WireProbeResult JSON.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/emaharmony/prizm/internal/budgetsup"
	ollamaprovider "github.com/emaharmony/prizm/internal/provider/ollama"
	"github.com/emaharmony/prizm/internal/wireprobe"
)

func main() {
	ledger := flag.String("ledger", "/tmp/prizm-b10/probe-ledger.json", "budget session ledger path")
	model := flag.String("model", "glm-5.3-flash:cloud", "registered model tag")
	effort := flag.String("effort", "low", "reasoning effort")
	maxTokens := flag.Int("max-tokens", 512, "provider output cap (num_predict)")
	timeout := flag.Duration("timeout", 10*time.Minute, "wall deadline")
	flag.Parse()
	gate, err := budgetsup.OpenSession(*ledger, budgetsup.Limits{
		MaxAttempts: 1, MaxInputTokens: 8000, MaxOutputTokens: 2000,
		WallClock: *timeout, HeadroomInputPct: 25,
	})
	if err != nil {
		fmt.Println("GATE-OPEN-FAIL", err)
		os.Exit(1)
	}
	gen := ollamaprovider.NewChatProvider("")
	res, err := wireprobe.RunWireProbe(context.Background(), gen, gate, *model, *effort, *maxTokens, *timeout)
	out, _ := json.MarshalIndent(res, "", " ")
	fmt.Println(string(out))
	if err != nil {
		fmt.Println("PROBE-ERR", err)
	}
}
