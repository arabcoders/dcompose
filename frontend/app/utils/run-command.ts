import { isMap, parseDocument, stringify } from 'yaml'
import type { ComposeBindMount, ComposeRunService, ComposeVolumeMount } from '~/types'

const resourceName = /^[a-zA-Z0-9][a-zA-Z0-9_.-]*$/
const shortMountModes = [
  'ro',
  'rw',
  'z',
  'Z',
  'shared',
  'rshared',
  'slave',
  'rslave',
  'private',
  'rprivate',
  'nocopy',
]
const mountAliases = new Map([
  ['src', 'source'],
  ['dst', 'target'],
  ['destination', 'target'],
  ['ro', 'readonly'],
])
const shortBooleanFlags = new Map([
  ['-d', '--detach'],
  ['-i', '--interactive'],
  ['-t', '--tty'],
])
const composeLiteral = (value: string) => value.replaceAll('$', () => '$$')

const shellWords = (input: string): Array<string> => {
  const source = input.replaceAll('\r\n', '\n').trimStart()
  if (source.includes('\0')) {
    throw new Error('Remove the null character from the command.')
  }
  const words: Array<string> = []
  let word: string | undefined
  let quote: "'" | '"' | undefined

  for (let index = 0; index < source.length; index++) {
    const char = source.charAt(index)
    const next = source.charAt(index + 1)
    if ('\\' === char && "'" !== quote) {
      if (!next) {
        throw new Error('Complete the backslash escape.')
      }
      if ('\n' === next || !quote || ['"', '\\', '$', '`'].includes(next)) {
        index++
        if ('\n' !== next) {
          word = (word ?? '') + next
        }
        continue
      }
    }
    if (quote === char) {
      quote = undefined
      continue
    }
    if (!quote && ("'" === char || '"' === char)) {
      quote = char
      word ??= ''
      continue
    }
    const expands = '$' === char && (/^[\w{(*@#?$!-]/.test(next) || (!quote && /['"]/.test(next)))
    if ("'" !== quote && ('`' === char || expands)) {
      throw new Error('Replace shell variables and substitutions with their values.')
    }
    if (!quote) {
      if ('\n' === char) {
        if (source.slice(index).trim()) {
          throw new Error('Paste one run command. End continued lines with a backslash.')
        }
        break
      }
      if (' ' === char || '\t' === char) {
        if (undefined !== word) {
          words.push(word)
          word = undefined
        }
        continue
      }
      if (/[;&|<>()]/.test(char) || ('#' === char && undefined === word)) {
        throw new Error('Paste one run command without shell operators or comments.')
      }
      if (/[?*]/.test(char) || ('~' === char && undefined === word)) {
        throw new Error('Replace shell patterns and home directory shortcuts with their values.')
      }
    }
    word = (word ?? '') + char
  }

  if (quote) {
    throw new Error('Close the quoted value.')
  }
  if (undefined !== word) {
    words.push(word)
  }
  return words
}

const addShortVolume = (value: string, volumes: Map<string, { name: string }>): string => {
  const [source, target, mode, extra] = value.split(':')
  if (
    !source ||
    undefined !== extra ||
    !(target ?? source).startsWith('/') ||
    (undefined !== mode && !mode.split(',').every((item) => shortMountModes.includes(item)))
  ) {
    throw new Error('Use a container path or a supported source:target[:mode] with --volume.')
  }
  if (undefined !== target && !source.startsWith('/') && !/^\.\.?(\/|$)/.test(source)) {
    if (!resourceName.test(source)) {
      throw new Error('Use a named volume or an absolute or dot-relative host path with --volume.')
    }
    volumes.set(source, { name: source })
  }
  return composeLiteral(value)
}

const addLongVolume = (
  value: string,
  volumes: Map<string, { name: string }>,
): ComposeBindMount | ComposeVolumeMount => {
  const fields = new Map<string, string>()
  for (const field of value.split(',')) {
    const [key = '', setting] = field.split(/=(.*)/s, 2)
    const name = mountAliases.get(key) ?? key
    const toggle = 'readonly' === name || 'volume-nocopy' === name
    if (
      fields.has(name) ||
      !(toggle || ['type', 'source', 'target'].includes(name)) ||
      (!toggle && !setting) ||
      setting?.includes('"')
    ) {
      throw new Error('Unsupported or repeated --mount option.')
    }
    fields.set(name, setting ?? 'true')
  }

  const type = fields.get('type') ?? 'volume'
  const source = fields.get('source')
  const target = fields.get('target')
  const readOnly = fields.get('readonly')
  const noCopy = fields.get('volume-nocopy')
  if (
    !target?.startsWith('/') ||
    [readOnly, noCopy].some((flag) => undefined !== flag && !['true', 'false'].includes(flag))
  ) {
    throw new Error('Use a container path and valid read-only or nocopy settings with --mount.')
  }
  const mount = {
    target: composeLiteral(target),
    read_only: undefined === readOnly ? undefined : 'true' === readOnly,
  }
  if ('bind' === type && source && /^(\/|\.\.?(\/|$))/.test(source) && undefined === noCopy) {
    return { ...mount, type, source: composeLiteral(source), bind: { create_host_path: false } }
  }
  if ('volume' === type && (undefined === source || resourceName.test(source))) {
    if (source) {
      volumes.set(source, { name: source })
    }
    return { ...mount, type, source, volume: 'true' === noCopy ? { nocopy: true } : undefined }
  }
  throw new Error('Use --mount with a bind path or named or anonymous volume.')
}

const appendRunService = (
  existing: string,
  service: ComposeRunService,
  volumes: Map<string, { name: string }>,
  networks: Map<string, { external: true }>,
): string => {
  const document = parseDocument(existing, { merge: false })
  if (
    document.errors.length ||
    (document.contents && (!isMap(document.contents) || document.has('<<')))
  ) {
    throw new Error('Fix the Compose file before appending a service.')
  }

  const section = (name: string) => {
    const node = document.get(name)
    if (undefined === node || null === node) {
      const mapping = document.createNode({})
      document.set(name, mapping)
      return mapping
    }
    if (!isMap(node) || node.has('<<')) {
      throw new Error(`Use a direct mapping for "${name}" before appending a service.`)
    }
    return node
  }

  const services = section('services')
  let name = 'app'
  for (let suffix = 2; services.has(name); suffix++) {
    name = `app-${suffix}`
  }
  services.set(name, document.createNode(service))

  for (const [kind, resources] of [
    ['volumes', volumes],
    ['networks', networks],
  ] as const) {
    if (0 === resources.size) {
      continue
    }
    const target = section(kind)
    for (const [key, definition] of resources) {
      if (!target.has(key)) {
        target.set(key, document.createNode(definition))
        continue
      }
      const current = target.get(key)
      const fields = Object.entries(definition)
      if (
        !isMap(current) ||
        current.tag ||
        current.items.length !== fields.length ||
        !fields.every(([field, value]) => current.get(field) === value)
      ) {
        throw new Error(
          `The Compose file already defines "${key}" in ${kind} with different settings.`,
        )
      }
    }
  }

  return document.toString({ lineWidth: 0 })
}

export const runCommandToCompose = (input: string, existing?: string): string => {
  const args = shellWords(input)
  let index = 'sudo' === args[0] ? 1 : 0
  const engine = args[index++]
  if ('container' === args[index]) {
    index++
  }
  if (('docker' !== engine && 'podman' !== engine) || 'run' !== args[index++]) {
    throw new Error('Paste a docker run or podman run command.')
  }

  const service: ComposeRunService = { image: '' }
  const volumes = new Map<string, { name: string }>()
  const networks = new Map<string, { external: true }>()
  const setRunMode = (flag: string, value: string) => {
    if ('true' !== value && 'false' !== value) {
      throw new Error(`Use true or false with ${flag}.`)
    }
    if ('--interactive' === flag) {
      service.stdin_open = 'true' === value
    }
    if ('--tty' === flag) {
      service.tty = 'true' === value
    }
  }

  for (; index < args.length && args[index]?.startsWith('-'); index++) {
    let arg = args[index]!
    if ('--' === arg) {
      index++
      break
    }

    // Short boolean flags may be grouped, including before a flag that takes a value.
    const group = /^-([dit]+)([^=].*|)$/s.exec(arg)
    if (group) {
      for (const flag of group[1]!) {
        setRunMode(shortBooleanFlags.get(`-${flag}`)!, 'true')
      }
      if (!group[2]) {
        continue
      }
      arg = `-${group[2]}`
    }
    const attached = /^(-[epv])(?![=])(.+)$/s.exec(arg)
    const equal = arg.indexOf('=')
    const option = attached?.[1] ?? (-1 === equal ? arg : arg.slice(0, equal))
    const flag = shortBooleanFlags.get(option) ?? option
    const inline = attached?.[2] ?? (-1 === equal ? undefined : arg.slice(equal + 1))
    if (['--detach', '--interactive', '--tty'].includes(flag)) {
      setRunMode(flag, inline ?? 'true')
      continue
    }

    const readValue = (allowEmpty = false) => {
      const value = inline ?? args[++index]
      if (
        undefined === value ||
        (!allowEmpty && '' === value) ||
        (undefined === inline && value.startsWith('-'))
      ) {
        throw new Error(`Provide a value for ${flag}.`)
      }
      return value
    }
    switch (flag) {
      case '--name': {
        const value = readValue()
        if (!resourceName.test(value)) {
          throw new Error('Use a valid container name with --name.')
        }
        service.container_name = value
        break
      }
      case '-e':
      case '--env': {
        const value = readValue()
        if (value.startsWith('=')) {
          throw new Error('Provide an environment variable name.')
        }
        service.environment ??= []
        service.environment.push(composeLiteral(value))
        break
      }
      case '--env-file':
        service.env_file ??= []
        // Match run's literal values instead of interpreting quotes and dollar signs as Compose syntax.
        service.env_file.push({ path: composeLiteral(readValue()), format: 'raw' })
        break
      case '--device':
        service.devices ??= []
        service.devices.push(composeLiteral(readValue()))
        break
      case '--cap-add':
      case '--cap-drop': {
        const value = readValue()
        const capabilities = 'podman' === engine ? value.split(',') : [value]
        if (!capabilities.every((capability) => /^[a-zA-Z0-9_]+$/.test(capability))) {
          throw new Error(`Provide a capability name with ${flag}.`)
        }
        const key = '--cap-add' === flag ? 'cap_add' : 'cap_drop'
        service[key] ??= []
        service[key].push(...capabilities)
        break
      }
      case '-p':
      case '--publish':
        service.ports ??= []
        service.ports.push(composeLiteral(readValue()))
        break
      case '-v':
      case '--volume':
        service.volumes ??= []
        service.volumes.push(addShortVolume(readValue(), volumes))
        break
      case '--mount':
        service.volumes ??= []
        service.volumes.push(addLongVolume(readValue(), volumes))
        break
      case '--net':
      case '--network': {
        const value = readValue()
        if (/^(host|none|bridge|container:[a-zA-Z0-9][a-zA-Z0-9_.-]*)$/.test(value)) {
          if (service.network_mode || networks.size) {
            throw new Error('Use a network mode or named networks, without combining them.')
          }
          service.network_mode = value
        } else if (
          resourceName.test(value) &&
          !['default', 'private', 'pasta', 'slirp4netns'].includes(value)
        ) {
          if (service.network_mode) {
            throw new Error('Use a network mode or named networks, without combining them.')
          }
          networks.set(value, { external: true })
        } else {
          throw new Error(
            'Unsupported --network value. Use a named network or host, none, or bridge.',
          )
        }
        break
      }
      case '--restart': {
        const value = readValue()
        if (!/^(no|always|unless-stopped|on-failure(:\d+)?)$/.test(value)) {
          throw new Error('Use a valid restart policy with --restart.')
        }
        service.restart = value
        break
      }
      case '--entrypoint': {
        const value = readValue(true)
        service.entrypoint = value ? [composeLiteral(value)] : []
        break
      }
      case '--rm':
        throw new Error('--rm has no equivalent in a Compose file.')
      default:
        throw new Error(
          /^--?[\w-]+$/.test(flag) ? `Unsupported run option: ${flag}.` : 'Unsupported run option.',
        )
    }
  }

  const image = args[index]
  if (!image || /\s/.test(image) || image.startsWith('-')) {
    throw new Error('Provide a container image after the run options.')
  }
  if (
    service.ports?.length &&
    ('host' === service.network_mode || service.network_mode?.startsWith('container:'))
  ) {
    throw new Error(
      'Remove published ports when using host networking or sharing another container’s network.',
    )
  }
  service.image = composeLiteral(image)
  if (index + 1 < args.length) {
    service.command = args.slice(index + 1).map(composeLiteral)
  }
  if (networks.size) {
    service.networks = [...networks.keys()]
  }

  if (undefined !== existing) {
    return appendRunService(existing, service, volumes, networks)
  }
  return stringify(
    {
      services: { app: service },
      volumes: volumes.size ? Object.fromEntries(volumes) : undefined,
      networks: networks.size ? Object.fromEntries(networks) : undefined,
    },
    { lineWidth: 0, version: '1.1' },
  )
}
