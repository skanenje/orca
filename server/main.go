package main

import (
    "context"
    "encoding/json"
    "fmt"
    "log"
    "net"
    "net/http"
    "time"

    pb "orca/gen"

    "google.golang.org/grpc"
    "google.golang.org/protobuf/types/known/timestamppb"
)

// ---- CoinGecko response shape ----
type CoinGeckoResponse map[string]struct {
    USD           float64 `json:"usd"`
    USD24hVol     float64 `json:"usd_24h_vol"`
    USDMarketCap  float64 `json:"usd_market_cap"`
    USD1hChange   float64 `json:"usd_1h_change"`
    USD24hChange  float64 `json:"usd_24h_change"`
    USD7dChange   float64 `json:"usd_7d_change"`
}

// ---- Chain mapping ----
var chainMap = map[string]pb.ChainType{
    "bitcoin":  pb.ChainType_BITCOIN,
    "ethereum": pb.ChainType_ETHEREUM,
    "celo":     pb.ChainType_CELO,
    "matic-network": pb.ChainType_POLYGON,
}

// ---- Fetch from CoinGecko ----
func fetchFromCoinGecko(symbols []string) ([]pb.PriceTick, error) {
    ids := ""
    for i, s := range symbols {
        if i > 0 {
            ids += ","
        }
        ids += s
    }

    url := fmt.Sprintf(
        "https://api.coingecko.com/api/v3/simple/price?ids=%s&vs_currencies=usd&include_market_cap=true&include_24hr_vol=true&include_24hr_change=true&include_1hr_change=true&include_7d_change=true",
        ids,
    )

    resp, err := http.Get(url)
    if err != nil {
        return nil, fmt.Errorf("coingecko fetch failed: %w", err)
    }
    defer resp.Body.Close()

    var cgData CoinGeckoResponse
    if err := json.NewDecoder(resp.Body).Decode(&cgData); err != nil {
        return nil, fmt.Errorf("decode failed: %w", err)
    }

    var ticks []pb.PriceTick
    for id, data := range cgData {
        chain, ok := chainMap[id]
        if !ok {
            chain = pb.ChainType_CHAIN_UNKNOWN
        }

        // Anomaly: flag if 1h change is beyond ±5%
        isAnomalous := data.USD1hChange > 5.0 || data.USD1hChange < -5.0

        tick := pb.PriceTick{
            Asset: &pb.Asset{
                Symbol: id,
                Chain:  chain,
                Type:   pb.AssetType_NATIVE_COIN,
            },
            PriceUsd:      data.USD,
            Volume_24HUsd: data.USD24hVol,
            MarketCapUsd:  data.USDMarketCap,
            ChangePct_1H:  data.USD1hChange,
            ChangePct_24H: data.USD24hChange,
            ChangePct_7D:  data.USD7dChange,
            Exchange:      "coingecko",
            IsAnomalous:   isAnomalous,
            ObservedAt:    timestamppb.New(time.Now()),
        }
        ticks = append(ticks, tick)
    }
    return ticks, nil
}

// ---- gRPC server implementation ----
type priceServer struct {
    pb.UnimplementedPriceServiceServer
}

// Unary RPC — fetch once and return
func (s *priceServer) GetPrices(ctx context.Context, req *pb.PriceRequest) (*pb.PriceResponse, error) {
    log.Printf("[GetPrices] requested symbols: %v", req.Symbols)

    ticks, err := fetchFromCoinGecko(req.Symbols)
    if err != nil {
        return nil, err
    }

    result := make([]*pb.PriceTick, len(ticks))
    for i := range ticks {
        result[i] = &ticks[i]
    }

    return &pb.PriceResponse{Ticks: result}, nil
}

// Server streaming RPC — push a tick every 15 seconds
func (s *priceServer) StreamPrices(req *pb.PriceRequest, stream pb.PriceService_StreamPricesServer) error {
    log.Printf("[StreamPrices] streaming symbols: %v", req.Symbols)

    for {
        ticks, err := fetchFromCoinGecko(req.Symbols)
        if err != nil {
            log.Printf("fetch error: %v", err)
        } else {
            for i := range ticks {
                if err := stream.Send(&ticks[i]); err != nil {
                    return err  // client disconnected
                }
                log.Printf("[stream] sent %s @ $%.2f", ticks[i].Asset.Symbol, ticks[i].PriceUsd)
            }
        }

        // CoinGecko free tier: respect rate limits
        time.Sleep(15 * time.Second)
    }
}

// ---- Main ----
func main() {
    lis, err := net.Listen("tcp", ":50051")
    if err != nil {
        log.Fatalf("failed to listen: %v", err)
    }

    s := grpc.NewServer()
    pb.RegisterPriceServiceServer(s, &priceServer{})

    log.Println("Orca Price Server listening on :50051")
    if err := s.Serve(lis); err != nil {
        log.Fatalf("failed to serve: %v", err)
    }
}
