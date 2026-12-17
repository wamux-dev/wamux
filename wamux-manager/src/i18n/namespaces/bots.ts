import { registerNamespace, type Namespace } from '../translations';

/** Translation namespace for the multi-bot Typebot list. */
export const botsNs: Namespace = {
  pt: {
    'bots.title': 'Bots configurados',
    'bots.hint':
      'Vários bots podem ser configurados; o primeiro habilitado atende a instância.',
    'bots.new': 'Novo bot',
    'bots.edit': 'Editar',
    'bots.duplicate': 'Duplicar',
    'bots.active': 'Ativo',
    'bots.copySuffix': 'cópia',
  },
  en: {
    'bots.title': 'Configured bots',
    'bots.hint':
      'Several bots may be configured; the first enabled one answers for the instance.',
    'bots.new': 'New bot',
    'bots.edit': 'Edit',
    'bots.duplicate': 'Duplicate',
    'bots.active': 'Active',
    'bots.copySuffix': 'copy',
  },
  es: {
    'bots.title': 'Bots configurados',
    'bots.hint':
      'Se pueden configurar varios bots; el primero habilitado atiende la instancia.',
    'bots.new': 'Nuevo bot',
    'bots.edit': 'Editar',
    'bots.duplicate': 'Duplicar',
    'bots.active': 'Activo',
    'bots.copySuffix': 'copia',
  },
  fr: {
    'bots.title': 'Bots configurés',
    'bots.hint':
      'Plusieurs bots peuvent être configurés ; le premier activé répond pour l’instance.',
    'bots.new': 'Nouveau bot',
    'bots.edit': 'Modifier',
    'bots.duplicate': 'Dupliquer',
    'bots.active': 'Actif',
    'bots.copySuffix': 'copie',
  },
};

registerNamespace(botsNs);
