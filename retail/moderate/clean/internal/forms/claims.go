package forms

type Claim struct {
	Reviewer                    string `json:",omitempty"`
	ID, Actor, Currency, Status string
	Points, Due                 int
}
type Support struct {
	Claims map[string]Claim `json:",omitempty"`
}
