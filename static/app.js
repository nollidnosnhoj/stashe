document.addEventListener('alpine:init', () => {
  const numbersKey = 'stashe.lineNumbers'
  Alpine.data('snippetEditor', () => ({
    restoreEditor() {
      try {
        this.$refs.lineToggle.checked = localStorage.getItem(numbersKey) === 'true'
      } catch {
        // The toggle still works when browser storage is disabled.
      }
      this.paint()
    },
    toggleNumbers() {
      this.numberLines()
      try {
        localStorage.setItem(numbersKey, String(this.$refs.lineToggle.checked))
      } catch {
        // Keep the setting for this editor session.
      }
    },
    numberLines() {
      const { body, numbers, lineToggle } = this.$refs
      numbers.hidden = !lineToggle.checked
      if (!numbers.hidden) {
        // Mirror the text so wrapped rows take up space without extra numbers.
        const lines = body.value.split('\n')
        numbers.parentElement.style.setProperty('--digits', Math.max(2, String(lines.length).length))
        while (numbers.childElementCount > lines.length) numbers.lastChild.remove()
        lines.forEach((line, index) => {
          const row = numbers.children[index] || numbers.appendChild(document.createElement('div'))
          if (row.textContent !== line) row.textContent = line
        })
      }
      this.syncScroll()
    },
    paint() {
      this.numberLines()
      const { body, language, syntax } = this.$refs
      const aliases = { 'C++': 'cpp', Dockerfile: 'docker', Terraform: 'hcl' }
      const name = aliases[language.value] || language.value.toLowerCase()
      const grammar = window.Prism?.languages[name]
      const text = body.value
      // Keep the native text visible if highlighting is unavailable.
      syntax.hidden = true
      if (!grammar || !text || text.length > 100000 || name === 'text') return
      try {
        syntax.innerHTML = Prism.highlight(text, grammar, name) + (text.endsWith('\n') ? ' ' : '')
        syntax.hidden = false
        this.syncScroll()
      } catch {
        syntax.hidden = true
      }
    },
    syncScroll() {
      const { body, syntax, numbers } = this.$refs
      numbers.scrollTop = body.scrollTop
      syntax.scrollTop = body.scrollTop
      syntax.scrollLeft = body.scrollLeft
    }
  }))

  Alpine.data('tagPicker', () => ({
    selected: [],
    matches: [],
    active: -1,
    setup(field) {
      // Keep the original comma-separated field usable when JS is disabled.
      field.removeAttribute('name')
      this.$refs.serialized.disabled = false
      this.commit(field.value)
    },
    close() {
      this.matches = []
      this.active = -1
    },
    combined(value) {
      const additions = value.split(',').map(s => s.trim().toLowerCase()).filter(Boolean)
      return [...new Set([...this.selected, ...additions])]
    },
    sync(tags) {
      const value = tags.join(',')
      const valid = [...value].length <= 512
      this.$refs.field.setCustomValidity(valid ? '' : 'Tags must fit within 512 characters.')
      this.$refs.serialized.value = value
      return valid
    },
    commit(value) {
      const tags = this.combined(value)
      if (this.sync(tags)) {
        this.selected = tags
        this.$refs.field.value = ''
      }
      this.close()
    },
    update(event) {
      const value = this.$refs.field.value
      if (!event.isComposing && value.includes(',')) {
        this.commit(value)
      } else {
        this.sync(this.combined(value))
        this.suggest()
      }
    },
    remove(tag) {
      this.selected = this.selected.filter(item => item !== tag)
      this.sync(this.combined(this.$refs.field.value))
      this.$refs.field.focus()
      this.suggest()
    },
    suggest() {
      const prefix = this.$refs.field.value.trim().toLowerCase()
      const used = new Set(this.selected)
      const space = 512 - [...this.selected.join(',')].length - (used.size ? 1 : 0)
      this.matches = this.$root.dataset.tags.split(',').filter(tag =>
        tag && tag.startsWith(prefix) && !used.has(tag) && [...tag].length <= space
      ).slice(0, 6)
      this.active = -1
    },
    choose(tag) {
      this.$refs.field.focus()
      this.commit(tag)
    },
    navigate(event) {
      if (event.isComposing) return
      if (event.key === 'Escape') {
        this.close()
      } else if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
        if (!this.matches.length) this.suggest()
        const count = this.matches.length
        if (!count) return
        event.preventDefault()
        const down = event.key === 'ArrowDown'
        this.active = this.active < 0 ? (down ? 0 : count - 1)
          : (this.active + (down ? 1 : -1) + count) % count
      } else if (event.key === 'Backspace' && !event.target.value && this.selected.length) {
        event.preventDefault()
        if (!event.repeat) this.remove(this.selected.at(-1))
      } else if (event.key === 'Enter' || event.key === ',') {
        event.preventDefault()
        this.choose(this.matches[this.active] ?? event.target.value)
      }
    }
  }))

  Alpine.data('viewerToggle', setting => ({
    restore() {
      try {
        this.$el.checked = localStorage.getItem('stashe.' + setting) === 'true'
      } catch {
        // The native checkbox still works when storage is blocked.
      }
    },
    save() {
      try {
        localStorage.setItem('stashe.' + setting, String(this.$el.checked))
      } catch {
        // Keep the current page's setting if storage is unavailable.
      }
    }
  }))

  Alpine.data('snippetViewer', () => ({
    content: '',
    request: null,
    failed: false,
    get revealed() {
      return this.content !== ''
    },
    async reveal() {
      if (this.request) return
      const request = new AbortController()
      this.request = request
      this.failed = false
      try {
        const response = await fetch(this.$root.dataset.contentUrl, { signal: request.signal })
        if (!response.ok) throw Error()
        const content = await response.text()
        if (this.request !== request) return
        this.content = content
        this.$nextTick(() => {
          if (this.revealed) this.$refs.hideButton.focus()
        })
      } catch {
        if (this.request === request) this.failed = true
      } finally {
        if (this.request === request) this.request = null
      }
    },
    hide() {
      this.reset()
      this.$nextTick(() => this.$refs.revealButton.focus())
    },
    reset() {
      this.request?.abort()
      this.request = null
      this.content = ''
      this.failed = false
    }
  }))

  Alpine.data('clipboard', (initialLabel = 'Copy') => ({
    label: initialLabel,
    async copy() {
      try {
        const { link, url } = this.$root.dataset
        let text
        if (link) {
          text = new URL(link, window.location.origin).href
        } else {
          const response = await fetch(url)
          if (!response.ok) throw Error()
          text = await response.text()
        }
        try {
          await navigator.clipboard.writeText(text)
        } catch {
          const field = document.createElement('textarea')
          field.value = text
          field.style.cssText = 'position:fixed;top:0;opacity:0'
          document.body.append(field)
          field.select()
          try {
            if (!document.execCommand('copy')) throw Error()
          } finally {
            field.remove()
          }
        }
        this.label = 'Copied!'
      } catch {
        this.label = 'Copy failed'
      }
      setTimeout(() => this.label = initialLabel, 2200)
    }
  }))
})
