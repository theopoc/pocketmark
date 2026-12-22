"""Build and sign the iOS shortcut served by Pocketmark. Signing requires macOS signed in to iCloud."""
import hashlib
from pathlib import Path
import plistlib
import subprocess
import tempfile

ROOT = Path(__file__).resolve().parents[1]
SIGNED = ROOT / "internal/webui/static/Pocketmark.shortcut"
CHECKSUMS = ROOT / "internal/webui/ios-shortcut.sha256"
SHARED_INPUT = {"Type": "ExtensionInput"}
CONTAINS, HAS_ANY_VALUE = 99, 100


def uuid(number):
    return f"504D0000-0000-4000-8000-{number:012d}"


def output(number, name, **extra):
    return {"Type": "ActionOutput", "OutputUUID": uuid(number), "OutputName": name, **extra}


def attachment(variable):
    return {"Value": variable, "WFSerializationType": "WFTextTokenAttachment"}


def text(*parts):
    """Text with variables; each one is a U+FFFC placeholder plus an attachment range."""
    string, attachments = "", {}
    for part in parts:
        if isinstance(part, dict):
            attachments[f"{{{len(string)}, 1}}"] = part
            part = "\ufffc"
        string += part
    return {"Value": {"string": string, "attachmentsByRange": attachments}, "WFSerializationType": "WFTextTokenString"}


def dictionary(key, value):
    item = {"WFItemType": 0, "WFKey": text(key), "WFValue": value}
    return {"Value": {"WFDictionaryFieldValueItems": [item]}, "WFSerializationType": "WFDictionaryFieldValue"}


def action(name, **parameters):
    return {"WFWorkflowActionIdentifier": f"is.workflow.actions.{name}", "WFWorkflowActionParameters": parameters}


def lookup(number, key, source):
    return action("getvalueforkey", UUID=uuid(number), WFInput=attachment(source), WFDictionaryKey=key)


def when(group, variable, comparison, matched, otherwise):
    def branch(mode, **parameters):
        return action("conditional", GroupingIdentifier=uuid(group), WFControlFlowMode=mode, **parameters)

    condition = {"Type": "Variable", "Variable": attachment(variable)}
    return [branch(0, WFInput=condition, **comparison), *matched, branch(1), *otherwise, branch(2)]


def notification(body):
    return action("notification", WFNotificationActionTitle="Pocketmark", WFNotificationActionBody=body)


def source():
    """The unsigned shortcut. It holds no address or key: iOS asks for both on import."""
    server, key = output(3, "Updated Text"), output(2, "Text")
    response = output(6, "Contents of URL")
    saved = output(7, "Dictionary Value")
    response_text = {**response, "Aggrandizements": [
        {"Type": "WFCoercionVariableAggrandizement", "CoercionItemClass": "WFStringContentItem"}]}
    save = [
        # iOS 27 drops this input when it is a plain attachment instead of text.
        action("detect.link", UUID=uuid(5), WFInput=text(SHARED_INPUT)),
        action("downloadurl", UUID=uuid(6), ShowHeaders=True, WFURL=text(server, "/api/links"),
               WFHTTPMethod="POST", WFHTTPBodyType="JSON",
               WFHTTPHeaders=dictionary("Authorization", text("Bearer ", key)),
               WFJSONValues=dictionary("url", text(output(5, "URLs")))),
        lookup(7, "id", response),
        *when(101, saved, {"WFCondition": HAS_ANY_VALUE},
              [notification("Saved to Pocketmark")], [notification(text(response_text))]),
    ]
    not_connected = [action(
        "alert", WFAlertActionTitle="Pocketmark is not connected", WFAlertActionCancelButtonShown=False,
        WFAlertActionMessage="In Pocketmark, open Settings, then Mobile & browser, and install this shortcut again.")]
    return plistlib.dumps({
        "WFWorkflowActions": [
            action("gettext", UUID=uuid(1), WFTextActionText=""),
            action("gettext", UUID=uuid(2), WFTextActionText=""),
            # The address may be typed: a trailing slash would redirect the request and lose its body.
            action("text.replace", UUID=uuid(3), WFInput=text(output(1, "Text")), WFReplaceTextFind=r"[\s/]+$",
                   WFReplaceTextReplace="", WFReplaceTextRegularExpression=True),
            # An empty text still counts as a value, so look for a web address instead.
            *when(100, server, {"WFCondition": CONTAINS, "WFConditionalActionString": "://"}, save, not_connected),
        ],
        "WFWorkflowImportQuestions": [
            {"ActionIndex": index, "Category": "Parameter", "ParameterKey": "WFTextActionText", "DefaultValue": "",
             "Text": question}
            for index, question in enumerate((
                "Server address, for example https://pocketmark.example.com",
                "API key copied from Pocketmark"))],
        "WFWorkflowClientVersion": "2700.0.4",
        "WFWorkflowMinimumClientVersion": 900,
        "WFWorkflowMinimumClientVersionString": "900",
        "WFWorkflowIcon": {"WFWorkflowIconStartColor": 463140863, "WFWorkflowIconGlyphNumber": 59511},
        "WFWorkflowInputContentItemClasses": ["WFURLContentItem", "WFStringContentItem"],
        "WFWorkflowOutputContentItemClasses": [],
        "WFWorkflowTypes": ["ActionExtension"],
        "WFWorkflowHasShortcutInputVariables": True,
    }, fmt=plistlib.FMT_BINARY)


def checksums():
    return "".join(f"{hashlib.sha256(data).hexdigest()}  {name}\n"
                   for name, data in (("source", source()), (SIGNED.name, SIGNED.read_bytes())))


def main():
    with tempfile.TemporaryDirectory() as directory:
        path = Path(directory, "Pocketmark.shortcut")
        path.write_bytes(source())
        signed = Path(directory, "signed.shortcut")
        subprocess.run(["shortcuts", "sign", "--mode", "anyone", "--input", str(path), "--output", str(signed)],
                       check=True)
        SIGNED.write_bytes(signed.read_bytes())
    CHECKSUMS.write_text(checksums())


if __name__ == "__main__":
    main()
