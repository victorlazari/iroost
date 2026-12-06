# lib/pokemon.zsh: the art of the Pokémon theme (docs/pokemon.md). Sourced by bin/iroost after $STATE is set.
#
# The panel (internal/pokemon) gives every session a Pokémon and draws it. What stays here is the cutter: `iroost
# _art N` downloads Pokémon N's sheets (PMD SpriteCollab, CC BY-NC 4.0; never shipped) and cuts them with ImageMagick
# into $STATE/pokemon-art/NNNN, for the panel's cards and the browser strip. PK_MODE is the theme, for `iroost doctor`:
# IROOST_POKEMON wins; else what the panel's [≡ menu] saved in $CONFIG/pokemon; else sprite.
PK_MODE=${IROOST_POKEMON:-}
[[ -z $PK_MODE && -r $CONFIG/pokemon ]] && PK_MODE=$(<$CONFIG/pokemon)
[[ $PK_MODE == (off|text|sprite) ]] || PK_MODE=sprite
PK_ART=$STATE/pokemon-art
PK_BASE=https://raw.githubusercontent.com/PMDCollab/SpriteCollab/master/sprite

# ---- art -------------------------------------------------------------------------------------------------------------

# _pk_anim NAME: the sheet name, frame size and durations (game frames, 1/60 s) of a SpriteCollab animation in A_SHEET,
# A_FW, A_FH and A_DUR, following <CopyOf>; BLOCKS holds AnimData.xml, one <Anim> per element. False when it has none.
_pk_anim() {
  local want=$1 b i seen=0 d
  while (( seen++ < 3 )); do
    b=; for i in $BLOCKS; do [[ $i == *"<Name>$want</Name>"* ]] && { b=$i; break }; done
    [[ -n $b ]] || return 1
    if [[ $b == *"<CopyOf>"* ]]; then want=${${b#*<CopyOf>}%%</CopyOf>*}; continue; fi
    A_SHEET=$want
    A_FW=${${b#*<FrameWidth>}%%</FrameWidth>*}; A_FH=${${b#*<FrameHeight>}%%</FrameHeight>*}
    d=${${b#*<Durations>}%%</Durations>*}; d=${d//<Duration>/}
    A_DUR=( ${(s:</Duration>:)d} )
    [[ $A_FW == <-> && $A_FH == <-> ]] && (( $#A_DUR )) && [[ ${(j::)A_DUR} == <-> ]] && return 0
    return 1
  done
  return 1
}

# _pk_gif SHEET FW FH ROW OUT DURATION...: one row of a sheet as an animated GIF at twice the size (nearest neighbour).
# IM is the ImageMagick command. A sheet with fewer rows than asked for uses its last one.
_pk_gif() {
  local sheet=$1 fw=$2 fh=$3 row=$4 out=$5 rows expr i n
  shift 5
  local -a d=( "$@" ); n=$#d
  rows=$(( $($IM $sheet -format %h info: 2>/dev/null) / fh )) || return 1
  (( rows >= 1 )) || return 1
  (( row >= rows )) && row=$(( rows - 1 ))
  expr=$(( d[n] * 100 / 60 ))
  for (( i = n - 1; i >= 1; i-- )); do expr="t==$(( i - 1 ))?$(( d[i] * 100 / 60 )):$expr"; done
  $IM $sheet -crop $(( n * fw ))x${fh}+0+$(( row * fh )) +repage -crop ${fw}x${fh} +repage -scale 200% \
    -set delay "%[fx:$expr]" -set dispose Background -loop 0 $out 2>/dev/null
}

# _pk_ans SHEET FW FH OUT: frame 0 of the sheet's first row as three lines of half blocks (ten columns, six pixels)
_pk_ans() {
  local line k x y e=$'\e' px
  local -A P
  local -a t b out
  $IM $1 -crop ${2}x${3}+0+0 +repage -alpha set -trim +repage -background none -gravity center -resize 10x6 \
      -extent 10x6 -depth 8 txt:- 2>/dev/null |
    while IFS= read -r line; do
      [[ $line == (#b)([0-9]##),([0-9]##):\ \(([0-9.]##),([0-9.]##),([0-9.]##),([0-9.]##)\)* ]] || continue
      k="$match[1],$match[2]"; P[$k]="${match[3]%.*} ${match[4]%.*} ${match[5]%.*} ${match[6]%.*}"
    done
  (( $#P )) || return 1
  for (( y = 0; y < 6; y += 2 )); do
    line=
    for (( x = 0; x < 10; x++ )); do
      k="$x,$y"; t=( ${=P[$k]:-0 0 0 0} ); k="$x,$(( y + 1 ))"; b=( ${=P[$k]:-0 0 0 0} )
      if (( t[4] >= 128 && b[4] >= 128 )); then line+="${e}[38;2;$t[1];$t[2];$t[3];48;2;$b[1];$b[2];$b[3]m▀"
      elif (( t[4] >= 128 )); then line+="${e}[0m${e}[38;2;$t[1];$t[2];$t[3]m▀"
      elif (( b[4] >= 128 )); then line+="${e}[0m${e}[38;2;$b[1];$b[2];$b[3]m▄"
      else line+="${e}[0m "; fi
    done
    out+=( "$line${e}[0m" )
  done
  print -rl -- $out >$4
}

# _pk_png SHEET FW FH OUT: frame 0 of the sheet's first row as a 240x144 PNG, the sprite scaled by a whole number (crisp
# pixels) and standing at the bottom, for the Kitty graphics placement (ten cells by three, a cell about twice as tall
# as it is wide)
_pk_png() {
  local f=$tmp/f.png w h k
  $IM $1 -crop ${2}x${3}+0+0 +repage -alpha set -trim +repage $f 2>/dev/null || return 1
  w=$($IM $f -format %w info: 2>/dev/null) h=$($IM $f -format %h info: 2>/dev/null)
  [[ $w == <-> && $h == <-> ]] && (( w > 0 && h > 0 )) || return 1
  k=$(( 132 / h )); (( 220 / w < k )) && k=$(( 220 / w )); (( k < 1 )) && k=1
  $IM $f -scale $(( k * 100 ))% -background none -gravity south -extent 240x144 $4 2>/dev/null
}

# pk_fetch N: cut Pokémon N's art into $PK_ART/NNNN (walkR walkL idleR idleL sleep as GIFs, meta.json with their sizes
# and visible boxes, term.ans and term-sleep.ans for the cards). meta.json is written last: its presence means done.
# False, and no new try for a minute, when it cannot (no network, no curl or ImageMagick, no such sprite).
pk_fetch() {
  local n=$1 num=${(l:4::0:)1} dir tmp rc=1 f
  local -a IM BLOCKS A_DUR
  local A_SHEET A_FW A_FH
  dir=$PK_ART/$num tmp=$PK_ART/.tmp-$num
  [[ $n == <1-151> ]] || return 1
  [[ -s $dir/meta.json && -s $dir/term.png ]] && return 0
  (( $+commands[curl] )) || return 1
  if (( $+commands[magick] )); then IM=( magick ); elif (( $+commands[convert] )); then IM=( convert ); else return 1; fi
  mkdir -p $PK_ART
  local -a recent=( $PK_ART/$num.fail(Nms-60) ); (( $#recent )) && return 1
  if ! mkdir $PK_ART/$num.lock 2>/dev/null; then
    local -a stale=( $PK_ART/$num.lock(Nms+180) )
    (( $#stale )) || return 1
    rm -rf $PK_ART/$num.lock; mkdir $PK_ART/$num.lock 2>/dev/null || return 1
  fi
  {
    rm -rf $tmp; mkdir -p $tmp || return 1
    curl -sf -m 20 -o $tmp/AnimData.xml $PK_BASE/$num/AnimData.xml || return 1
    local flat; flat=$(tr -d ' \t\r\n' <$tmp/AnimData.xml); flat=${flat//<\/Anim>/<\/Anim>$'\n'}
    BLOCKS=( ${(f)flat} )
    local -A SH FW FH DUR
    local nm
    for nm in Walk Idle Sleep; do
      _pk_anim $nm || { [[ $nm == Sleep ]] && continue; return 1 }
      SH[$nm]=$A_SHEET FW[$nm]=$A_FW FH[$nm]=$A_FH DUR[$nm]="$A_DUR"
      [[ -s $tmp/$A_SHEET-Anim.png ]] ||
        curl -sf -m 30 -o $tmp/$A_SHEET-Anim.png $PK_BASE/$num/$A_SHEET-Anim.png || return 1
    done
    # No sleep animation: the first idle frame, eyes and all.
    [[ -n $SH[Sleep] ]] || { SH[Sleep]=$SH[Idle] FW[Sleep]=$FW[Idle] FH[Sleep]=$FH[Idle] DUR[Sleep]=$DUR[Idle] }
    local -A ROW=( walkR 2 walkL 6 idleR 1 idleL 7 sleep 0 ) SRC=( walkR Walk walkL Walk idleR Idle idleL Idle sleep Sleep )
    local g meta= sep= box w h bw bh bx by
    for g in walkR walkL idleR idleL sleep; do
      nm=$SRC[$g]
      _pk_gif $tmp/$SH[$nm]-Anim.png $FW[$nm] $FH[$nm] $ROW[$g] $tmp/$g.gif ${=DUR[$nm]} || return 1
      box=$($IM $tmp/$g.gif -coalesce -background none -flatten -format %@ info: 2>/dev/null)
      if [[ $box == (#b)(<->)x(<->)+(<->)+(<->) ]]; then bw=$match[1] bh=$match[2] bx=$match[3] by=$match[4]
      else bw=0 bh=0 bx=0 by=0; fi
      w=$(( FW[$nm] * 2 )) h=$(( FH[$nm] * 2 ))
      meta+="$sep\"$g\":{\"w\":$w,\"h\":$h,\"x\":$bx,\"y\":$by,\"bw\":$bw,\"bh\":$bh}"
      sep=,
    done
    _pk_ans $tmp/$SH[Idle]-Anim.png $FW[Idle] $FH[Idle] $tmp/term.ans || return 1
    _pk_ans $tmp/$SH[Sleep]-Anim.png $FW[Sleep] $FH[Sleep] $tmp/term-sleep.ans || cp $tmp/term.ans $tmp/term-sleep.ans
    _pk_png $tmp/$SH[Idle]-Anim.png $FW[Idle] $FH[Idle] $tmp/term.png || return 1
    _pk_png $tmp/$SH[Sleep]-Anim.png $FW[Sleep] $FH[Sleep] $tmp/term-sleep.png || cp $tmp/term.png $tmp/term-sleep.png
    rm -f $tmp/f.png
    print -r -- "{$meta}" >$tmp/meta.json
    rm -f $tmp/*-Anim.png $tmp/AnimData.xml
    rm -rf $dir; mv $tmp $dir && rc=0
  } always {
    rm -rf $tmp; rmdir $PK_ART/$num.lock 2>/dev/null
    (( rc )) && : >$PK_ART/$num.fail
  }
  return $rc
}
