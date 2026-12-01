<script lang="ts">
  import { t } from '../../lib/i18n'
  import { settings } from '../../lib/stores/settings.svelte'
  import { ALIAS_PREFIX, cleanAlias } from './extras'

  // The short name of a saved command, typed in Terminal to expand it (M62).
  interface Props {
    value: string
    /** The name of the command that already has this short name here, '' if none. */
    clash: string
  }

  let { value = $bindable(), clash }: Props = $props()

  const s = t.snippets
  const prefix = ALIAS_PREFIX
</script>

<label class="field">
  <span>{s.alias}</span>
  <div class="alias" class:bad={clash !== ''}>
    <span class="pre" aria-hidden="true">{prefix}</span>
    <input
      class="input mono"
      type="text"
      bind:value
      oninput={() => (value = cleanAlias(value))}
      placeholder="dv-log"
      spellcheck="false"
      autocomplete="off"
    />
  </div>
  {#if clash}
    <small class="clash">{s.aliasTaken(clash)}</small>
  {:else if value && settings.terminalAbbrev}
    <small>{s.aliasHint(value)}</small>
  {/if}
</label>

<style>
  .alias {
    position: relative;
    display: flex;
  }

  .pre {
    position: absolute;
    left: 9px;
    top: 50%;
    translate: 0 -50%;
    font-family: var(--font-mono);
    color: var(--fg-subtle);
    pointer-events: none;
  }

  .alias input {
    flex: 1;
    padding-left: 20px;
  }

  .bad input {
    border-color: var(--danger);
  }

  .clash {
    color: var(--danger);
  }

  .mono {
    font-family: var(--font-mono);
  }
</style>
