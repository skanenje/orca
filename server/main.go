package main

import (
    "fmt"
    "log"
    pb "orca/gen"
    "google.golang.org/protobuf/proto"
)

func main() {
    eth := &pb.Asset{
        Symbol: "ETH",
        Name:   "Ethereum",
        Chain:  pb.ChainType_ETHEREUM,
        Type:   pb.AssetType_NATIVE_COIN,
    }

    signal := &pb.Signal{
        Asset:     eth,
        Direction: pb.SignalDirection_BULLISH,
        Strength:  0.78,
        Confidence: 0.84,
        PriceFinding: &pb.AgentFinding{
            AgentId: "price_agent",
            Score:   0.72,
            Summary: "Volume spike 340% above 30d average",
            Evidence: []string{"vol_spike", "rsi_oversold"},
        },
        Synthesis: "Three signals converging bullish on ETH",
    }

    // Serialize
    binary, err := proto.Marshal(signal)
    if err != nil {
        log.Fatal(err)
    }

    // Deserialize
    signal2 := &pb.Signal{}
    if err := proto.Unmarshal(binary, signal2); err != nil {
        log.Fatal(err)
    }

    fmt.Printf("Original  : %s | %s | strength=%.2f\n",
        signal.Asset.Symbol, signal.Direction, signal.Strength)
    fmt.Printf("Serialized: %d bytes\n", len(binary))
    fmt.Printf("Recovered : %s | %s | strength=%.2f\n",
        signal2.Asset.Symbol, signal2.Direction, signal2.Strength)
    fmt.Printf("Finding   : %s\n", signal2.PriceFinding.Summary)
}
