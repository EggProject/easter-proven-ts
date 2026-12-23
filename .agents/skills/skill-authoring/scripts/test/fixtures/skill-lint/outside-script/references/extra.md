<x>/opt/tools/f3-same.sh
plain continuation
</x>

<x>/opt/a.sh
# heading
</x>

<x>/opt/a.sh
***
</x>

<x>/opt/a.sh
- item
</x>

<x>/opt/a.sh
1. item
</x>

<x>/opt/a.sh
> quote
</x>

<x>/opt/a.sh
<div>
</x>

<x>/opt/a.sh
<!-- comment -->
</x>

```bash
bash "$SKILL_DIR"/scripts/run.sh
bash "${CLAUDE_SKILL_DIR}"/scripts/run.sh
bash "$(dirname "$0")"/run.sh
bash "$(dirname "$0")/run.sh"
node "$ROOT"/scripts/x.mjs
```

Expansions: a${TOOLS}/x.sh build${DIR}/x.sh x-${HOME}/a.sh $(pwd)/x.sh $((1+2))/x.sh ${1}/x.sh ${X:-y}/x.sh ${X:-/opt}/x.sh ${#X}/x.sh
Special expansions: $@/x.sh $#/x.sh $?/x.sh $!/x.sh "$X"/x.sh `$X`/x.sh '$X'/x.sh
Glob prefixes: dir?/x.sh {a,b}/y.sh [ab]/z.sh
Nested extensionless: .agents/scripts/sub/tool
Nested extensionless quoted: ".agents/scripts/sub/tool", '.agents/scripts/sub/tool' and `.agents/scripts/sub/tool`
Extensionless punctuation in span: ".agents/scripts/fixture-no-ext.", `.agents/scripts/fixture-no-ext.` and '.agents/scripts/fixture-no-ext?'

``` /opt/tools/fence-info.sh
/opt/tools/fence-info-body.sh
```

~~~ /opt/tools/tilde-info.sh
~~~
