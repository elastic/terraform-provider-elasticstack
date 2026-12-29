// Package stubapi stands in for a generated client response type.
package stubapi

type Item struct{ Name string }

type Body struct {
	Item  Item
	Items []Item
}

// Response mirrors the generated shape: one pointer field per typed body.
type Response struct {
	JSON200 *Body
	JSON201 *Body
}
