---
title: Render corpus
tags: [reader, render]
owner:
  team: docs
draft: false
---

Preamble paragraph with *emphasis*, **strong**, ~~struck~~ and `code`.

# Blocks {#top}

A paragraph
over two lines with a hard break  
and an escaped \*star\* and &amp; entity.

## Lists

- one
- [ ] open task
- [x] done task

3. three
4. four

- loose

- items

> A plain quote.
>
> > Nested.

> [!NOTE]
> GitHub note body.

> [!tip]- Obsidian *title*
> Folded body.
>
> Second paragraph.

> [!faq] Custom
> Other kind.

## Code

```go title="x"
package main

func main() {}
```

```mermaid
graph TD
  A[Start] --> B[End]
```

```math
E = mc^2
```

$$
\int_0^1 x\,dx
$$

    indented code

## Tables

| Name | Count | Share |
|:-----|------:|:-----:|
| a    | 1,024 | 12.5% |
| b    | n/a   |       |

---

## HTML

<details open>
<summary>More <b>info</b></summary>

Hidden *body*.

</details>

<div class="box">
raw block
</div>

<a name="legacy"></a>

<details><summary>One line</summary>inline body</details>

Duplicate
=========

## Duplicate

#

Footnote ref[^n] here.

[^n]: The footnote text.

<details><summary>S</summary>
body
</details>
<div>after</div>
