# Twins {.Title #top lang=en}

{.Lead #intro}
A styled paragraph: *emph*, **strong**, **_strong emph_ start**, ***emph strong** end*,
in*word*emphasis, ~~struck~~, H~2~O, x^2^, ~a\ b~, ^c\ d^, `code`, $E=mc^2$ and
$$\int x$$, <b>bold</b>, `\newpage`{=latex}.\
After a hard break, [a span]{.Keyword #k1 note="a b"} and [a link](https://example.org "Ex"){.ext}.

Changes: {++inserted **text**++}{#c1}, {--deleted--}, {~~old~>new~~}{#c2 author=Ana},
{==marked==}{>>a comment on it<<} and {>>a point comment<<}; a field {{data.audience}}
and {{title}}; a note.[^n1] Specials: 5 \* 3 \_ \[x\] #1 \$5 \~ \^ \< & \&amp; \{ \@x.

{.Wide}
| Name | Value |
|:--|--:|
| a \| b | `x\|y` |

|  |  |
|---|---|
| no | header |
| at | all |

{#pic}
![alt text](assets/pic.png){width=50%}

{.Compact}
- one
- two
  1. nested a
  2. nested b

{source="A. Writer" lang=nl}
> A quote
>
> - with a list

{#code1}
```go
func main() {}
```

```{=html}
<div>raw</div>
```

{=docx #p1 text="opaque thing"}

:::: {.Note .Wide #n}
Inside a div.

::: Inner
Nested.
:::
::::

. . .

* * *

[^n1]: The note text.

    Its second paragraph.

[^unused]: A note nothing refers to.
