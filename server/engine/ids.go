package engine

type IDSeeds struct {
	LastBookID  uint64
	LastOrderID uint64
	LastTradeID uint64
	LastExecID  uint64
}

type IDGenerator struct {
	nextBookID  uint64
	nextOrderID uint64
	nextTradeID uint64
	nextExecID  uint64
}

func NewIDGenerator(seeds IDSeeds) *IDGenerator {
	return &IDGenerator{
		nextBookID:  seeds.LastBookID,
		nextOrderID: seeds.LastOrderID,
		nextTradeID: seeds.LastTradeID,
		nextExecID:  seeds.LastExecID,
	}
}

func (g *IDGenerator) NewBookID() uint64 {
	g.nextBookID++
	return g.nextBookID
}

func (g *IDGenerator) NewOrderID() uint64 {
	g.nextOrderID++
	return g.nextOrderID
}

func (g *IDGenerator) NewTradeID() uint64 {
	g.nextTradeID++
	return g.nextTradeID
}

func (g *IDGenerator) NewExecID() uint64 {
	g.nextExecID++
	return g.nextExecID
}
