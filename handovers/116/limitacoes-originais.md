# InQuire — limitações encontradas ao compor um dicionário jurídico

Relato de utilização real, para passar ao desenvolvedor.
Data: 15 de dezembro de 2026.

## Contexto do teste

- InQuire 0.25.0 (commit `5986914`, 13 de dezembro de 2026), compilado a partir
  de `github.com/LaPingvino/inquire` com Go 1.26.12, em Linux.
- Documento: dicionário jurídico português–tétum, ~224 mil palavras,
  7.186 parágrafos na fonte Word original.
- Composição: A4, duas colunas, margens espelhadas com gutter, Noto Serif
  9,5 pt, verbetes com recuo pendente, subverbetes recuados, cabeçalho
  corrente com a secção, rodapé com página/total, hifenização portuguesa.
- Resultado: PDF completo de 271 páginas em ~11 s; com o sistema de citações
  e bibliografia gerada, 283 páginas em ~14 s; DOCX da mesma fonte em ~1 s.
  O PDF sai etiquetado/acessível. `check` demora ~9 s neste documento.

## Limitações e pedidos

### 1. Justificação no PDF
`align = justify` é composto alinhado à esquerda no PDF (a documentação
di-lo). Em colunas estreitas de dicionário o alinhamento à esquerda é
defensável e até comum, mas um dicionário clássico espera o bloco
justificado. Pedido: justificação real no motor de PDF, idealmente com
controlo de espaçamento entre palavras.

### 2. Hifenização: sem padrões para tétum
Há padrões para português, não para tétum. Usar os portugueses nas
definições em tétum produz quebras duvidosas (ex.: «ar-madór», «la-kohi»).
Pedido: suporte para padrões adicionais fornecidos pelo utilizador, ou
inclusão de padrões de tétum; e, em geral, exceções de hifenização por
documento.

### 3. Cabeçalhos-guia de dicionário
O cabeçalho corrente mostra a secção (`{{section}}`), mas não encontrámos
forma implementada de mostrar o **primeiro e o último verbete da página**
(o «range indicator» clássico dos dicionários, desde Johnson). A
documentação menciona campos de heading mais avançados como desenho
futuro. Para um dicionário impresso isto é essencial. Pedido: campos
`{{first-headword}}` / `{{last-headword}}` ou equivalente, idealmente com
truncagem configurável (ex.: três primeiras letras).

### 4. Avisos falsos de transbordo em títulos de uma letra
`check` avisa que linhas como «H», «F», «O» (títulos de letra a 28 pt) e
«Referências» excedem a coluna por dezenas de pontos, e que «Referências»
é partida letra a letra; visualmente os títulos estão corretos na página.
Parece um cálculo de largura errado para títulos grandes em coluna, ou o
título da bibliografia gerada não herda o estilo esperado. Pedido:
corrigir a medição, ou permitir suprimir avisos por estilo.

### 5. Um só layout para o documento inteiro
As duas colunas aplicam-se também à página de título, guia de utilização e
prefácio, que ficam presos numa coluna. Não encontrámos forma simples de
mudar o número de colunas por secção (título a toda a largura, front
matter a uma coluna, corpo a duas). Pedido: layout por secção, ou blocos
que atravessam as colunas.

### 6. Versaletes verdadeiros
Não encontrámos propriedade de estilo para versaletes (small caps);
simulámos com maiúsculas em tamanho menor e espaçamento entre letras.
Funciona, mas não é o mesmo desenho. Pedido: `small-caps = true` em
estilos de carácter/parágrafo, usando o recurso OpenType quando existir.

### 7. Glifos de dicionário e cobertura das fontes
Usámos «◇» (U+25C7) e «⁓» (U+2053, traço ondulado de dicionário). Ambos
renderizam, mas o «⁓» sai muito parecido com o til do teclado e, no guia
de utilização, chegou a sair como «~». Não é claro se é a fonte ou
substituição silenciosa. Pedido: aviso em `check` quando um glifo cai
para fonte de reserva ou é substituído.

### 8. Citações: estilo por omissão e caixa dos títulos
O sistema de citações funciona (3.116 parênteses «cfr.» convertidos para
`[@sigla, localizador]`, 322 referências registadas, bibliografia gerada
no PDF e no DOCX), mas:
- o estilo por omissão é autor–ano com parênteses, inadequado para
  citações jurídicas por sigla; tivemos de escrever um CSL próprio;
- o CSL aplicado põe os títulos em caixa de frase, baixando maiúsculas de
  títulos portugueses («Código de processo civil»); não encontrámos forma
  óbvia de preservar a caixa original;
- a bibliografia gerada vai sempre para o fim (ou para um div `{#refs}`);
  num dicionário, a lista de diplomas citados vive nas páginas iniciais.
  O div resolve, mas seria útil poder intitulá-la e estilizá-la como as
  restantes secções sem o aviso de transbordo do ponto 4.
Pedido: um estilo CSL jurídico/de siglas incluído, preservação de caixa
configurável e controlo do título/estilo da bibliografia.

### 9. Avisos de dialeto em conteúdo gerado
`check` emite avisos `dialect_spelling` agregados («em 6.352 blocos»)
porque a fonte gerada usa `*x*` para negrito ao estilo Markdown. O aviso é
correto, mas neste volume deixa de ser acionável. Pedido: opção para
declarar o dialeto no frontmatter, ou suprimir avisos por código.

### 10. Maturidade e documentação
O README apresenta o InQuire como primeira versão. Na prática aguentou um
livro de 283 páginas sem falhar, o que é notável. O que mais fez falta foi
documentação de receitas para livros de referência (dicionários, manuais):
cabeçalhos-guia, layout por secção, citações jurídicas e índice de
verbetes são os casos que um exemplo oficial cobriria.

## O que funcionou especialmente bem

- Velocidade: livro inteiro recomposto em segundos, o que permite iterar
  convenções tipográficas com o autor em tempo real.
- Estilos de carácter com cor, espaçamento, fundo e raio (etiquetas).
- `check` com relatório por página; renderização de página como PNG para
  prova visual.
- Uma fonte, vários destinos: PDF etiquetado e DOCX editável com estilos,
  colunas, cabeçalho e paginação.
- Citações Pandoc/CSL com bibliografia gerada nos dois formatos.
