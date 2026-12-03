---
fields:
  candidates: {required: true, shape: list, min_items: 1}
  tags: {required: true, shape: list, inline: true, min_items: 2}
  sources: {shape: objects, keys: [name, url], min_items: 1}
---

# Min items test schema

Declares the `min_items` floor on a plain list, an inline list, and an
objects list.
