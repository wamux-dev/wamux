import { registerNamespace, type Namespace } from '../translations';

/** Translation namespace for the legal pages (Terms / Privacy). Prefixed keys. */
export const legalNs: Namespace = {
  pt: {
    'legal.updatedDate': '24 de setembro de 2026',

    // Termos de Serviço
    'legal.terms.title': 'Termos de Serviço',
    'legal.terms.subtitle': 'Condições de uso do {product} Manager.',

    'legal.terms.s1.title': '1. Sobre este software',
    'legal.terms.s1.p1':
      'O {product} é um servidor auto-hospedado, distribuído sob a Apache License 2.0. Ele expõe uma API REST e este painel web para criar, conectar e gerenciar instâncias do WhatsApp, enviar e receber mensagens e acompanhar eventos.',
    'legal.terms.s1.p2':
      'O software não é afiliado, endossado ou uma release oficial do WhatsApp/Meta.',

    'legal.terms.s2.title': '2. Aceitação destes termos',
    'legal.terms.s2.p1':
      'Ao acessar este painel, usar a API ou conectar uma instância, você concorda com estes termos. Se não concordar, não utilize o sistema.',
    'legal.terms.s2.p2':
      'Eles se aplicam ao operador da instalação — quem hospeda o servidor — e a todos os usuários que ele autorizar.',

    'legal.terms.s3.title': '3. Uso aceitável',
    'legal.terms.s3.li1':
      'Cumprir os Termos de Serviço do WhatsApp/Meta e a legislação aplicável, inclusive as regras de proteção de dados.',
    'legal.terms.s3.li2':
      'Não enviar spam, mensagens não solicitadas em massa ou conteúdo ilícito, abusivo ou enganoso.',
    'legal.terms.s3.li3':
      'Não usar o sistema para violar direitos de terceiros.',
    'legal.terms.s3.p1':
      'O operador é o único responsável pelo conteúdo enviado e pelos contatos utilizados.',

    'legal.terms.s4.title': '4. Credenciais e acesso',
    'legal.terms.s4.p1Pre': 'A',
    'legal.terms.s4.p1Post':
      'e os tokens de instância são credenciais administrativas. Mantenha-as em segredo, use HTTPS e restrinja o acesso de rede ao servidor. Quem possui essas chaves tem controle total sobre as instâncias.',

    'legal.terms.s5.title': '5. Natureza não oficial e riscos',
    'legal.terms.s5.p1':
      'Este é um cliente não oficial do WhatsApp baseado no protocolo multi-dispositivo. O WhatsApp pode alterar ou bloquear clientes não oficiais a qualquer momento. O uso é por sua conta e risco, e podem ocorrer desconexões, bloqueio de número ou perda de mensagens.',

    'legal.terms.s6.title': '6. Ausência de garantias',
    'legal.terms.s6.p1':
      'O software é fornecido “como está”, sem garantias de qualquer tipo, expressas ou implícitas, incluindo adequação a um propósito específico ou não violação, conforme os termos da Apache License 2.0.',

    'legal.terms.s7.title': '7. Limitação de responsabilidade',
    'legal.terms.s7.p1':
      'Na extensão máxima permitida pela lei, os mantenedores do projeto não respondem por danos indiretos, incidentais ou consequentes, perda de dados, lucros cessantes ou bloqueio de contas decorrentes do uso do software.',

    'legal.terms.s8.title': '8. Licença e marca',
    'legal.terms.s8.p1Pre':
      'O código é licenciado sob a Apache License 2.0. Os textos completos estão em',
    'legal.terms.s8.p1Between1': ',',
    'legal.terms.s8.p1Between2': 'e',
    'legal.terms.s8.p1Post': 'na raiz do projeto.',
    'legal.terms.s8.repo': 'Repositório do projeto',

    'legal.terms.s9.title': '9. Alterações',
    'legal.terms.s9.p1':
      'Estes termos podem ser atualizados a qualquer momento. O uso continuado após uma alteração significa que você concorda com a versão revisada.',

    'legal.terms.s10.title': '10. Observação',
    'legal.terms.s10.p1':
      'Este texto é um modelo de exemplo para instalações auto-hospedadas. Revise e adapte com apoio jurídico antes de usá-lo em produção.',

    // Política de Privacidade
    'legal.privacy.title': 'Política de Privacidade',
    'legal.privacy.subtitle':
      'Como o {product} trata dados em uma instalação auto-hospedada.',

    'legal.privacy.s1.title': '1. Resumo',
    'legal.privacy.s1.p1':
      'No {product}, os dados ficam na infraestrutura de quem hospeda o sistema — o operador. O software não ativa licenças, não envia heartbeat e não faz telemetria para servidores de terceiros.',

    'legal.privacy.s2.title': '2. Quais dados o sistema trata',
    'legal.privacy.s2.li1Label': 'Autenticação:',
    'legal.privacy.s2.li1Pre': 'a',
    'legal.privacy.s2.li1Post':
      'configurada no servidor e os tokens por instância. No navegador, a URL da API e a chave usada no login podem ser guardadas no armazenamento local para manter a sessão.',
    'legal.privacy.s2.li2Label': 'Instâncias:',
    'legal.privacy.s2.li2Text':
      'identificadores, nome, estado de conexão, número/JID pareado e metadados de operação.',
    'legal.privacy.s2.li3Label': 'Mensagens e contatos:',
    'legal.privacy.s2.li3Pre': 'quando a persistência está habilitada (',
    'legal.privacy.s2.li3Post':
      '), mensagens enviadas e recebidas e metadados de conversa são gravados no banco; logs técnicos registram a operação do serviço.',

    'legal.privacy.s3.title': '3. Onde os dados ficam',
    'legal.privacy.s3.p1':
      'Em um banco PostgreSQL e em volumes locais do servidor do operador. Nada disso é enviado aos mantenedores deste projeto. Para falar com o WhatsApp, o servidor estabelece conexão direta com a infraestrutura do WhatsApp/Meta, como parte do protocolo.',

    'legal.privacy.s4.title': '4. Finalidades e base legal',
    'legal.privacy.s4.p1':
      'Os dados são tratados para operar o serviço: autenticar o acesso, conectar instâncias, enviar e receber mensagens e exibir o painel. O operador, na condição de controlador, deve definir a base legal adequada — por exemplo, execução de contrato, consentimento ou legítimo interesse — conforme a LGPD/GDPR e a legislação local.',

    'legal.privacy.s5.title': '5. Compartilhamento',
    'legal.privacy.s5.p1':
      'Não há venda de dados. O compartilhamento ocorre apenas com o WhatsApp/Meta, por ser inerente ao funcionamento do protocolo, e com terceiros que o operador decidir integrar.',

    'legal.privacy.s6.title': '6. Segurança',
    'legal.privacy.s6.p1Pre': 'Mantenha a',
    'legal.privacy.s6.p1Mid':
      'em segredo, sirva o painel e a API por HTTPS, restrinja o acesso de rede e desative o Swagger público (',
    'legal.privacy.s6.p1Post':
      ') em hosts expostos à internet. Essas medidas ficam a cargo do operador.',

    'legal.privacy.s7.title': '7. Retenção e exclusão',
    'legal.privacy.s7.p1Pre':
      'As mensagens persistidas são podadas após o período definido em',
    'legal.privacy.s7.p1Mid': '(',
    'legal.privacy.s7.p1Post':
      'mantém indefinidamente). Instâncias e demais dados podem ser removidos pelo painel ou diretamente no banco pelo operador.',

    'legal.privacy.s8.title': '8. Direitos do titular',
    'legal.privacy.s8.p1':
      'Titulares de dados — por exemplo, contatos que trocam mensagens com as instâncias — devem procurar o operador da instalação para exercer seus direitos. O operador é o controlador e responde pelas solicitações.',

    'legal.privacy.s9.title': '9. Observação',
    'legal.privacy.s9.p1':
      'Este texto é um modelo de exemplo para instalações auto-hospedadas. Revise e adapte com apoio jurídico antes de usá-lo em produção.',
  },
  en: {
    'legal.updatedDate': 'September 24, 2026',

    // Terms of Service
    'legal.terms.title': 'Terms of Service',
    'legal.terms.subtitle': 'Conditions of use of {product} Manager.',

    'legal.terms.s1.title': '1. About this software',
    'legal.terms.s1.p1':
      '{product} is a self-hosted server, distributed under the Apache License 2.0. It exposes a REST API and this web panel to create, connect and manage WhatsApp instances, send and receive messages and track events.',
    'legal.terms.s1.p2':
      'The software is not affiliated with, endorsed by or an official release of WhatsApp/Meta.',

    'legal.terms.s2.title': '2. Acceptance of these terms',
    'legal.terms.s2.p1':
      'By accessing this panel, using the API or connecting an instance, you agree to these terms. If you do not agree, do not use the system.',
    'legal.terms.s2.p2':
      'They apply to the operator of the installation — whoever hosts the server — and to all users they authorize.',

    'legal.terms.s3.title': '3. Acceptable use',
    'legal.terms.s3.li1':
      'Comply with the WhatsApp/Meta Terms of Service and applicable legislation, including data protection rules.',
    'legal.terms.s3.li2':
      'Do not send spam, unsolicited bulk messages or unlawful, abusive or misleading content.',
    'legal.terms.s3.li3':
      'Do not use the system to violate the rights of third parties.',
    'legal.terms.s3.p1':
      'The operator is solely responsible for the content sent and the contacts used.',

    'legal.terms.s4.title': '4. Credentials and access',
    'legal.terms.s4.p1Pre': 'The',
    'legal.terms.s4.p1Post':
      'and the instance tokens are administrative credentials. Keep them secret, use HTTPS and restrict network access to the server. Whoever holds these keys has full control over the instances.',

    'legal.terms.s5.title': '5. Unofficial nature and risks',
    'legal.terms.s5.p1':
      'This is an unofficial WhatsApp client based on the multi-device protocol. WhatsApp may change or block unofficial clients at any time. Use is at your own risk, and disconnections, number bans or message loss may occur.',

    'legal.terms.s6.title': '6. No warranties',
    'legal.terms.s6.p1':
      'The software is provided “as is”, without warranties of any kind, express or implied, including fitness for a particular purpose or non-infringement, under the terms of the Apache License 2.0.',

    'legal.terms.s7.title': '7. Limitation of liability',
    'legal.terms.s7.p1':
      'To the maximum extent permitted by law, the project maintainers are not liable for indirect, incidental or consequential damages, data loss, lost profits or account bans arising from the use of the software.',

    'legal.terms.s8.title': '8. License and trademark',
    'legal.terms.s8.p1Pre':
      'The code is licensed under the Apache License 2.0. The full texts are in',
    'legal.terms.s8.p1Between1': ',',
    'legal.terms.s8.p1Between2': 'and',
    'legal.terms.s8.p1Post': 'at the project root.',
    'legal.terms.s8.repo': 'Project repository',

    'legal.terms.s9.title': '9. Changes',
    'legal.terms.s9.p1':
      'These terms may be updated at any time. Continued use after a change means you agree to the revised version.',

    'legal.terms.s10.title': '10. Note',
    'legal.terms.s10.p1':
      'This text is a sample template for self-hosted installations. Review and adapt it with legal support before using it in production.',

    // Privacy Policy
    'legal.privacy.title': 'Privacy Policy',
    'legal.privacy.subtitle':
      'How {product} handles data in a self-hosted installation.',

    'legal.privacy.s1.title': '1. Summary',
    'legal.privacy.s1.p1':
      'In {product}, data stays on the infrastructure of whoever hosts the system — the operator. The software does not activate licenses, does not send heartbeats and does not perform telemetry to third-party servers.',

    'legal.privacy.s2.title': '2. What data the system handles',
    'legal.privacy.s2.li1Label': 'Authentication:',
    'legal.privacy.s2.li1Pre': 'the',
    'legal.privacy.s2.li1Post':
      'configured on the server and the per-instance tokens. In the browser, the API URL and the key used at login may be stored in local storage to keep the session.',
    'legal.privacy.s2.li2Label': 'Instances:',
    'legal.privacy.s2.li2Text':
      'identifiers, name, connection state, paired number/JID and operation metadata.',
    'legal.privacy.s2.li3Label': 'Messages and contacts:',
    'legal.privacy.s2.li3Pre': 'when persistence is enabled (',
    'legal.privacy.s2.li3Post':
      '), sent and received messages and conversation metadata are written to the database; technical logs record the operation of the service.',

    'legal.privacy.s3.title': '3. Where the data is stored',
    'legal.privacy.s3.p1':
      "In a PostgreSQL database and in local volumes on the operator's server. None of this is sent to the maintainers of this project. To talk to WhatsApp, the server establishes a direct connection to the WhatsApp/Meta infrastructure, as part of the protocol.",

    'legal.privacy.s4.title': '4. Purposes and legal basis',
    'legal.privacy.s4.p1':
      'The data is processed to operate the service: authenticate access, connect instances, send and receive messages and display the panel. The operator, as controller, must define the appropriate legal basis — for example, performance of a contract, consent or legitimate interest — in accordance with the LGPD/GDPR and local legislation.',

    'legal.privacy.s5.title': '5. Sharing',
    'legal.privacy.s5.p1':
      'There is no sale of data. Sharing occurs only with WhatsApp/Meta, as it is inherent to the operation of the protocol, and with third parties that the operator decides to integrate.',

    'legal.privacy.s6.title': '6. Security',
    'legal.privacy.s6.p1Pre': 'Keep the',
    'legal.privacy.s6.p1Mid':
      'secret, serve the panel and the API over HTTPS, restrict network access and disable the public Swagger (',
    'legal.privacy.s6.p1Post':
      ") on hosts exposed to the internet. These measures are the operator's responsibility.",

    'legal.privacy.s7.title': '7. Retention and deletion',
    'legal.privacy.s7.p1Pre':
      'Persisted messages are pruned after the period defined in',
    'legal.privacy.s7.p1Mid': '(',
    'legal.privacy.s7.p1Post':
      'keeps them indefinitely). Instances and other data can be removed through the panel or directly in the database by the operator.',

    'legal.privacy.s8.title': '8. Data subject rights',
    'legal.privacy.s8.p1':
      'Data subjects — for example, contacts who exchange messages with the instances — must contact the operator of the installation to exercise their rights. The operator is the controller and is responsible for the requests.',

    'legal.privacy.s9.title': '9. Note',
    'legal.privacy.s9.p1':
      'This text is a sample template for self-hosted installations. Review and adapt it with legal support before using it in production.',
  },
  es: {
    "legal.updatedDate": "24 de septiembre de 2026",
    "legal.terms.title": "Términos de servicio",
    "legal.terms.subtitle": "Condiciones de uso de {product} Manager.",
    "legal.terms.s1.title": "1. Acerca de este software",
    "legal.terms.s1.p1": "{product} es un servidor autohospedado distribuido bajo la licencia Apache 2.0. Expone un REST API y este panel web para crear, conectar y administrar instancias WhatsApp, enviar y recibir mensajes y realizar un seguimiento de eventos.",
    "legal.terms.s1.p2": "El software no está afiliado, respaldado ni es una versión oficial de WhatsApp/Meta.",
    "legal.terms.s2.title": "2. Aceptación de estos términos",
    "legal.terms.s2.p1": "Al acceder a este panel, utilizar API o conectar una instancia, acepta estos términos. Si no está de acuerdo, no utilice el sistema.",
    "legal.terms.s2.p2": "Se aplican al operador de la instalación (quien aloja el servidor) y a todos los usuarios que autoriza.",
    "legal.terms.s3.title": "3. Uso Aceptable",
    "legal.terms.s3.li1": "Cumplir con los WhatsApp/Meta Términos de Servicio y la legislación aplicable, incluidas las normas de protección de datos.",
    "legal.terms.s3.li2": "No envíes spam, mensajes masivos no solicitados ni contenidos ilícitos, abusivos o engañosos.",
    "legal.terms.s3.li3": "No utilice el sistema para violar los derechos de terceros.",
    "legal.terms.s3.p1": "El operador es el único responsable del contenido enviado y de los contactos utilizados.",
    "legal.terms.s4.title": "4. Credenciales y acceso",
    "legal.terms.s4.p1Pre": "EL",
    "legal.terms.s4.p1Post": "y la instancia tokens son credenciales administrativas. Manténgalos en secreto, use HTTPS y restrinja el acceso de red al servidor. Quien posee estas claves tiene control total sobre las instancias.",
    "legal.terms.s5.title": "5. Naturaleza no oficial y riesgos",
    "legal.terms.s5.p1": "Este es un cliente WhatsApp no oficial basado en el protocolo multidispositivo. WhatsApp puede cambiar o bloquear clientes no oficiales en cualquier momento. El uso es bajo su propia responsabilidad y pueden producirse desconexiones, bloqueo de números o pérdida de mensajes.",
    "legal.terms.s6.title": "6. Falta de garantías",
    "legal.terms.s6.p1": "El software se proporciona \"tal cual\", sin garantías de ningún tipo, ya sean expresas o implícitas, incluida la idoneidad para un propósito particular o la no infracción de los términos de la Licencia Apache 2.0.",
    "legal.terms.s7.title": "7. Limitación de responsabilidad",
    "legal.terms.s7.p1": "En la medida máxima permitida por la ley, los mantenedores del proyecto no son responsables de daños indirectos, incidentales o consecuentes, pérdida de datos, pérdida de ganancias o bloqueo de cuentas que surjan del uso del software.",
    "legal.terms.s8.title": "8. Licencia y marca",
    "legal.terms.s8.p1Pre": "El código tiene la licencia Apache 2.0. Los textos completos están en",
    "legal.terms.s8.p1Between1": ",",
    "legal.terms.s8.p1Between2": "y",
    "legal.terms.s8.p1Post": "en la raíz del proyecto.",
    "legal.terms.s8.repo": "Repositorio de proyectos",
    "legal.terms.s9.title": "9. Cambios",
    "legal.terms.s9.p1": "Estos términos pueden actualizarse en cualquier momento. El uso continuo después de un cambio significa que acepta la versión revisada.",
    "legal.terms.s10.title": "10. Observación",
    "legal.terms.s10.p1": "Este texto es una plantilla de ejemplo para instalaciones autohospedadas. Revisar y adaptar con soporte legal antes de usarlo en producción.",
    "legal.privacy.title": "política de privacidad",
    "legal.privacy.subtitle": "Cómo {product} maneja los datos en una instalación autohospedada.",
    "legal.privacy.s1.title": "1. Resumen",
    "legal.privacy.s1.p1": "En {product}, los datos permanecen en la infraestructura de quien aloja el sistema: el operador. El software no activa licencias, no envía latidos y no realiza telemetría a servidores de terceros.",
    "legal.privacy.s2.title": "2. ¿Qué datos procesa el sistema?",
    "legal.privacy.s2.li1Label": "Autenticación:",
    "legal.privacy.s2.li1Pre": "el",
    "legal.privacy.s2.li1Post": "configurado en el servidor y el tokens por instancia. En el navegador, el URL de API y la clave utilizada para iniciar sesión se pueden guardar en el almacenamiento local para mantener la sesión.",
    "legal.privacy.s2.li2Label": "Instancias:",
    "legal.privacy.s2.li2Text": "identificadores, nombre, estado de conexión, número emparejado/JID y metadatos de operación.",
    "legal.privacy.s2.li3Label": "Mensajes y contactos:",
    "legal.privacy.s2.li3Pre": "cuando la persistencia está habilitada (",
    "legal.privacy.s2.li3Post": "), los mensajes enviados y recibidos y los metadatos de las conversaciones se registran en la base de datos; Los registros técnicos registran el funcionamiento del servicio.",
    "legal.privacy.s3.title": "3. Dónde residen los datos",
    "legal.privacy.s3.p1": "En una base de datos PostgreSQL y en volúmenes locales del servidor del operador. Nada de esto se envía a los mantenedores de este proyecto. Para hablar con WhatsApp, el servidor establece una conexión directa con la infraestructura WhatsApp/Meta, como parte del protocolo.",
    "legal.privacy.s4.title": "4. Finalidades y base jurídica",
    "legal.privacy.s4.p1": "Los datos se procesan para operar el servicio: autenticar el acceso, conectar instancias, enviar y recibir mensajes y mostrar el panel. El operador, como responsable del tratamiento, debe definir la base jurídica adecuada (por ejemplo, ejecución de un contrato, consentimiento o interés legítimo) de conformidad con la LGPD/GDPR y la legislación local.",
    "legal.privacy.s5.title": "5. Compartir",
    "legal.privacy.s5.p1": "No hay venta de datos. La compartición sólo se produce con WhatsApp/Meta, por ser inherente al funcionamiento del protocolo, y con terceros que el operador decida integrar.",
    "legal.privacy.s6.title": "6. Seguridad",
    "legal.privacy.s6.p1Pre": "Mantenga el",
    "legal.privacy.s6.p1Mid": "servir en secreto al panel y API por HTTPS, restringir el acceso a la red y deshabilitar el Swagger público (",
    "legal.privacy.s6.p1Post": ") en hosts expuestos a Internet. Estas medidas son responsabilidad del operador.",
    "legal.privacy.s7.title": "7. Conservación y supresión",
    "legal.privacy.s7.p1Pre": "Los mensajes persistentes se eliminan después del período definido en",
    "legal.privacy.s7.p1Mid": "(",
    "legal.privacy.s7.p1Post": "se mantiene indefinidamente). El operador puede eliminar instancias y otros datos a través del panel o directamente en la base de datos.",
    "legal.privacy.s8.title": "8. Derechos del titular",
    "legal.privacy.s8.p1": "Los titulares de los datos (por ejemplo, los contactos que intercambian mensajes con las instancias) deben ponerse en contacto con el operador de la instalación para ejercer sus derechos. El operador es el controlador y responde a las solicitudes.",
    "legal.privacy.s9.title": "9. Observación",
    "legal.privacy.s9.p1": "Este texto es una plantilla de ejemplo para instalaciones autohospedadas. Revisar y adaptar con soporte legal antes de usarlo en producción.",
  },
  fr: {
    "legal.updatedDate": "24 septembre 2026",
    "legal.terms.title": "Conditions d'utilisation",
    "legal.terms.subtitle": "Conditions d'utilisation de {product} Manager.",
    "legal.terms.s1.title": "1. À propos de ce logiciel",
    "legal.terms.s1.p1": "{product} est un serveur auto-hébergé distribué sous la licence Apache 2.0. Il expose un API REST et ce tableau de bord Web pour créer, connecter et gérer les instances WhatsApp, envoyer et recevoir des messages et suivre les événements.",
    "legal.terms.s1.p2": "Le logiciel n'est ni affilié, ni approuvé par, ni une version officielle de WhatsApp/Meta.",
    "legal.terms.s2.title": "2. Acceptation de ces conditions",
    "legal.terms.s2.p1": "En accédant à ce tableau de bord, en utilisant API ou en connectant une instance, vous acceptez ces conditions. Si vous n’êtes pas d’accord, n’utilisez pas le système.",
    "legal.terms.s2.p2": "Elles s'appliquent à l'exploitant de l'installation (quel que soit celui qui héberge le serveur) et à tous les utilisateurs qu'il autorise.",
    "legal.terms.s3.title": "3. Utilisation acceptable",
    "legal.terms.s3.li1": "Respectez les conditions d'utilisation de WhatsApp/Meta et la législation applicable, y compris les règles de protection des données.",
    "legal.terms.s3.li2": "N'envoyez pas de spam, de messages massifs non sollicités ou de contenu illégal, abusif ou trompeur.",
    "legal.terms.s3.li3": "N'utilisez pas le système pour violer les droits de tiers.",
    "legal.terms.s3.p1": "L'opérateur est seul responsable du contenu envoyé et des contacts utilisés.",
    "legal.terms.s4.title": "4. Informations d'identification et accès",
    "legal.terms.s4.p1Pre": "LE",
    "legal.terms.s4.p1Post": "et l'instance tokens sont des informations d'identification administratives. Gardez-les secrets, utilisez HTTPS et restreignez l'accès réseau au serveur. Celui qui possède ces clés a le contrôle total sur les instances.",
    "legal.terms.s5.title": "5. Caractère non officiel et risques",
    "legal.terms.s5.p1": "Il s'agit d'un client WhatsApp non officiel basé sur le protocole multi-appareils. WhatsApp peut modifier ou bloquer les clients non officiels à tout moment. L'utilisation se fait à vos propres risques et des déconnexions, blocages de numéros ou pertes de messages peuvent survenir.",
    "legal.terms.s6.title": "6. Manque de garanties",
    "legal.terms.s6.p1": "Le logiciel est fourni « tel quel », sans garantie d'aucune sorte, expresse ou implicite, y compris l'adéquation à un usage particulier ou la non-contrefaçon selon les termes de la licence Apache 2.0.",
    "legal.terms.s7.title": "7. Limitation de responsabilité",
    "legal.terms.s7.p1": "Dans la mesure permise par la loi, les responsables du projet ne sont pas responsables des dommages indirects, accessoires ou consécutifs, de la perte de données, de la perte de profits ou du blocage de comptes résultant de l'utilisation du logiciel.",
    "legal.terms.s8.title": "8. Licence et image de marque",
    "legal.terms.s8.p1Pre": "Le code est sous licence Apache License 2.0. Les textes complets sont à",
    "legal.terms.s8.p1Between1": ",",
    "legal.terms.s8.p1Between2": "et",
    "legal.terms.s8.p1Post": "à la base du projet.",
    "legal.terms.s8.repo": "Dépôt de projet",
    "legal.terms.s9.title": "9. Modifications",
    "legal.terms.s9.p1": "Ces conditions peuvent être mises à jour à tout moment. L'utilisation continue après une modification signifie que vous acceptez la version révisée.",
    "legal.terms.s10.title": "10. Observations",
    "legal.terms.s10.p1": "Ce texte est un exemple de modèle pour les installations auto-hébergées. Révisez et adaptez-le avec un support juridique avant de l’utiliser en production.",
    "legal.privacy.title": "politique de confidentialité",
    "legal.privacy.subtitle": "Comment {product} gère les données dans une installation auto-hébergée.",
    "legal.privacy.s1.title": "1. Résumé",
    "legal.privacy.s1.p1": "Dans {product}, les données restent dans l'infrastructure de celui qui héberge le système : l'opérateur. Le logiciel n'active pas de licences, n'envoie pas de battements de cœur et n'effectue pas de télémétrie vers des serveurs tiers.",
    "legal.privacy.s2.title": "2. Quelles données le système traite-t-il",
    "legal.privacy.s2.li1Label": "Authentification:",
    "legal.privacy.s2.li1Pre": "le",
    "legal.privacy.s2.li1Post": "configuré sur le serveur et le tokens par instance. Dans le navigateur, le URL de API et la clé utilisée pour la connexion peuvent être enregistrés dans le stockage local pour maintenir la session.",
    "legal.privacy.s2.li2Label": "Exemples :",
    "legal.privacy.s2.li2Text": "identifiants, nom, état de connexion, numéro apparié/JID et métadonnées d'opération.",
    "legal.privacy.s2.li3Label": "Messages et contacts :",
    "legal.privacy.s2.li3Pre": "lorsque la persistance est activée (",
    "legal.privacy.s2.li3Post": "), les messages envoyés et reçus et les métadonnées de conversation sont enregistrés dans la base de données ; Les journaux techniques enregistrent le fonctionnement du service.",
    "legal.privacy.s3.title": "3. Où résident les données",
    "legal.privacy.s3.p1": "Sur une base de données PostgreSQL et sur les volumes locaux du serveur opérateur. Rien de tout cela n'est envoyé aux responsables de ce projet. Pour parler à WhatsApp, le serveur établit une connexion directe avec l'infrastructure WhatsApp/Meta, dans le cadre du protocole.",
    "legal.privacy.s4.title": "4. Finalités et base juridique",
    "legal.privacy.s4.p1": "Les données sont traitées pour faire fonctionner le service : authentifier les accès, connecter les instances, envoyer et recevoir des messages et afficher le tableau de bord. L'opérateur, en tant que responsable du traitement, doit définir la base juridique appropriée — par exemple, exécution d'un contrat, consentement ou intérêt légitime — conformément à la LGPD/RGPD et à la législation locale.",
    "legal.privacy.s5.title": "5. Partage",
    "legal.privacy.s5.p1": "Il n'y a pas de vente de données. Le partage n'a lieu qu'avec WhatsApp/Meta, car il est inhérent au fonctionnement du protocole, et avec des tiers que l'opérateur décide d'intégrer.",
    "legal.privacy.s6.title": "6. Sécurité",
    "legal.privacy.s6.p1Pre": "Gardez le",
    "legal.privacy.s6.p1Mid": "servir secrètement le panneau et API par HTTPS, restreindre l'accès au réseau et désactiver le public Swagger (",
    "legal.privacy.s6.p1Post": ") sur les hôtes exposés à Internet. Ces mesures relèvent de la responsabilité de l'exploitant.",
    "legal.privacy.s7.title": "7. Conservation et suppression",
    "legal.privacy.s7.p1Pre": "Les messages persistants sont élagués après la période définie dans",
    "legal.privacy.s7.p1Mid": "(",
    "legal.privacy.s7.p1Post": "se conserve indéfiniment). Les instances et autres données peuvent être supprimées via le panneau ou directement dans la base de données par l'opérateur.",
    "legal.privacy.s8.title": "8. Droits du titulaire",
    "legal.privacy.s8.p1": "Les détenteurs de données, par exemple les contacts qui échangent des messages avec les instances, doivent contacter l'exploitant de l'installation pour exercer leurs droits. L'opérateur est le contrôleur et répond aux demandes.",
    "legal.privacy.s9.title": "9. Observations",
    "legal.privacy.s9.p1": "Ce texte est un exemple de modèle pour les installations auto-hébergées. Révisez et adaptez-le avec un support juridique avant de l’utiliser en production.",
  },
};

registerNamespace(legalNs);
