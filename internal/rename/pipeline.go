package rename

// Ctx is what a step knows about the item it renames.
type Ctx struct {
	Item  Item
	Index int // position in the list, from 0
	Count int // number of items in the list
}

// Step turns the name the previous step produced into a new one. Steps are
// checked when they are made (NewPattern), so Apply cannot fail.
type Step interface {
	Apply(c *Ctx, name string) string
}

// Pipeline is a list of steps applied in order; an empty one keeps names.
type Pipeline []Step

// Name returns the new name of c.Item.
func (p Pipeline) Name(c *Ctx) string {
	n := c.Item.Name
	for _, s := range p {
		n = s.Apply(c, n)
	}
	return n
}

// Preview computes the new names of items, in their order, and checks them
// against each other and the names in the folder (see Check). The items
// are taken as being in one folder, whatever their Folder.
func (p Pipeline) Preview(items []Item, existing []string) []Row {
	rows := make([]Row, len(items))
	c := Ctx{Count: len(items)}
	for i, it := range items {
		c.Item, c.Index = it, i
		rows[i] = Row{Old: it.Name, New: p.Name(&c), Folder: it.Folder}
	}
	Check(rows, existing)
	return rows
}

// PreviewTree is Preview for items in several folders (Item.Folder):
// each folder counts on its own (Ctx.Index and Ctx.Count start again) and
// is checked against its names in existing, keyed by Folder. The rows keep
// the order of the items.
func (p Pipeline) PreviewTree(items []Item, existing map[string][]string) []Row {
	rows := make([]Row, len(items))
	for f, idx := range byFolder(items) {
		group := make([]Item, len(idx))
		for k, i := range idx {
			group[k] = items[i]
		}
		for k, r := range p.Preview(group, existing[f]) {
			rows[idx[k]] = r
		}
	}
	return rows
}

// PreviewFolders is PreviewTree, but counts over all items, whatever their
// folder; only the check is per folder.
func (p Pipeline) PreviewFolders(items []Item, existing map[string][]string) []Row {
	rows := p.Preview(items, nil)
	for f, idx := range byFolder(items) {
		group := make([]Row, len(idx))
		for k, i := range idx {
			group[k] = rows[i]
		}
		Check(group, existing[f])
		for k, r := range group {
			rows[idx[k]] = r
		}
	}
	return rows
}

// byFolder returns the indices of items per Item.Folder, in their order.
func byFolder(items []Item) map[string][]int {
	groups := map[string][]int{}
	for i, it := range items {
		groups[it.Folder] = append(groups[it.Folder], i)
	}
	return groups
}
