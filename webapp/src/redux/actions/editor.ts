// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

/**
 *
 * (c) Copyright Ascensio System SIA 2026
 *
 * Licensed under the Apache License, Version 2.0 (the "License");
 * you may not use this file except in compliance with the License.
 * You may obtain a copy of the License at
 *
 *     http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 *
 */

import {openEditorTab} from 'util/editor';
import {isOpenEditorInNewTabEnabled} from 'util/file';

import type {Dispatch} from 'redux';

import type {FileInfo} from '@mattermost/types/files';

import {CLOSE_EDITOR_MODAL, OPEN_EDITOR_MODAL} from './types';

export const closeEditor = () => (dispatch: Dispatch) => {
    dispatch({
        type: CLOSE_EDITOR_MODAL,
    });
};

export const openEditor = (fileInfo: FileInfo, actionLink?: string) => (dispatch: Dispatch) => {
    dispatch({
        type: OPEN_EDITOR_MODAL,
        payload: fileInfo,
        ...(actionLink ? {actionLink} : {}),
    });
};

// Opens the editor the way the admin chose: in a new tab, or over the Mattermost window.
// Falls back to the in-window editor when the browser blocks the new tab.
export const launchEditor = (fileInfo: FileInfo, theme: string) => (dispatch: Dispatch) => {
    if (isOpenEditorInNewTabEnabled() && openEditorTab(fileInfo.id, theme === 'dark')) {
        return;
    }
    openEditor(fileInfo)(dispatch);
};
