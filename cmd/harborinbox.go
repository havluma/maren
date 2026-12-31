package cmd

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/havluma/carrier/msg"
	"github.com/havluma/maren/internal/caller"
)

// askHarbor gives the captain's words to the harbor (vessel append) and prints its answer, the line of
// its voice that says re: their id (vessel follow): 'maren harbor <words>'.
func askHarbor(words, looking string) error {
	text := words
	if looking != "" {
		text = looking + "\n" + text
	}
	id, err := harborAppend(text) // and vessel up when it does not live
	if err != nil {
		return err
	}
	ctx, stop := context.WithTimeout(context.Background(), 2*repoVesselLimit)
	defer stop()
	var answer error = errors.New("no answer from the harbor in time ('maren harbor --log')")
	followHarbor(ctx, id, func(_ string, v msg.Voice) {
		switch {
		case v.Kind == msg.Need && v.About == "turn":
			fmt.Println(v.Text)
			answer = errors.New("the harbor's turn failed")
		case caller.IsPerson(v.To) && slices.Contains(strings.Split(strings.ReplaceAll(strings.TrimPrefix(v.About, "re: "), " ", ""), ","), id):
			fmt.Println(v.Text)
			answer = nil
		default:
			return
		}
		stop()
	})
	return answer
}
