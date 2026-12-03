package check

type cached[K comparable, V any] struct {
	key    K
	val    V
	ok     bool
	Builds int
}

func (c *cached[K, V]) get(key K, build func() V) V {
	if c.ok && c.key == key {
		return c.val
	}
	c.key, c.val, c.ok = key, build(), true
	c.Builds++
	return c.val
}
