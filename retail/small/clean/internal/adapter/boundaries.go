package adapter

import (
	"encoding/json"
	"orders/internal/entity"
	"orders/internal/usecase"
)

type Memory struct{ book usecase.Book }

func New() *Memory {
	return &Memory{usecase.Book{Audience: map[string]bool{}, Outbox: map[string]entity.Delivery{}, Accounts: map[string]bool{}, Prices: map[string]int{}, Receipts: map[string]int{}, Sales: map[string]entity.Sale{}, Audit: []usecase.Event{}}}
}
func (m *Memory) Load() usecase.Book  { return m.book }
func (m *Memory) Save(b usecase.Book) { m.book = b }

type JSON struct{ Writer *json.Encoder }

func (j JSON) Present(code string, state usecase.State) error {
	return j.Writer.Encode(struct {
		Code  string
		State usecase.State
	}{code, state})
}
