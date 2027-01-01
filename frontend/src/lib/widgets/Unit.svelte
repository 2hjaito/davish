<script lang="ts">
  /**
   * The unit, or the words, that follow a value in a widget: faded and never as
   * heavy as the number beside it, so the figure reads first and the unit stays
   * quiet. Every widget sets its units through this one, so they all look alike.
   */
  interface Props {
    text: string
    /** `sm` beside a large figure, `xs` beside a small one, `same` as the number. */
    size?: 'sm' | 'xs' | 'same'
    /** Written against the number, with no gap before it, as a per cent sign is. */
    glued?: boolean
  }

  let { text, size = 'sm', glued = false }: Props = $props()
</script>

<small
  class="unit"
  class:glued
  class:sm={size === 'sm'}
  class:xs={size === 'xs'}
  class:same={size === 'same'}>{text}</small
>

<style>
  .unit {
    margin-inline-start: 3px;
    color: var(--fg-on-dark-muted);
    font-weight: 450;
  }

  /* A per cent sign keeps close to its number, as formatPct writes it. */
  .unit.glued {
    margin-inline-start: 0;
  }

  /* A step below the figure it follows: the number carries the reading. */
  .unit.sm {
    font-size: var(--text-xs);
  }

  .unit.xs {
    font-size: var(--text-xxs);
  }

  .unit.same {
    font-size: inherit;
  }
</style>
