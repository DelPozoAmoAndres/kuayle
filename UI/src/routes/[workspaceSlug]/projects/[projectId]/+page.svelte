<script lang="ts">
	import { onMount } from 'svelte';
	import { page } from '$app/state';
	import { goto } from '$app/navigation';
	import { getProject, updateProject, deleteProject, listProjects } from '$lib/api/projects';
	import { listLabels } from '$lib/api/labels';
	import { listMembers } from '$lib/api/members';
	import { getWorkspace } from '$lib/api/workspaces';
	import { hasPermission } from '$lib/security/permissions';
	import type { Role } from '$lib/security/roles';
	import { authState } from '$lib/features/auth/auth.state.svelte';
	import { issuesState } from '$lib/features/issues/issues.state.svelte';
	import { statusesState } from '$lib/features/issues/statuses.state.svelte';
	import type { Project, ProjectStatus } from '$lib/types/project';
	import type { Label as LabelType } from '$lib/types/label';
	import type { WorkspaceMember } from '$lib/types/workspace';
	import type { ViewFilter } from '$lib/types/view';
	import type { Issue, RelationType } from '$lib/types/issue';
	import IssueRow from '$lib/features/issues/IssueRow.svelte';
	import IssueListLoadMore from '$lib/features/issues/IssueListLoadMore.svelte';
	import IssueGroupHeader from '$lib/features/issues/IssueGroupHeader.svelte';
	import BulkActionBar from '$lib/features/issues/BulkActionBar.svelte';
	import AddRelationDialog from '$lib/features/issues/AddRelationDialog.svelte';
	import KanbanBoard from '$lib/features/issues/KanbanBoard.svelte';
	import FilterBuilder from '$lib/components/shared/FilterBuilder.svelte';
	import * as Tabs from '$lib/components/ui/tabs';
	import GanttChart from '$lib/features/projects/GanttChart.svelte';
	import EmptyState from '$lib/components/shared/EmptyState.svelte';
	import DatePickerPopover from '$lib/components/shared/DatePickerPopover.svelte';
	import { Badge } from '$lib/components/ui/badge';
	import { Button } from '$lib/components/ui/button';
	import { Label } from '$lib/components/ui/label';
	import * as Dialog from '$lib/components/ui/dialog';
	import * as Select from '$lib/components/ui/select';
	import * as Popover from '$lib/components/ui/popover';
	import { getGitHubStatus } from '$lib/api/github';
	import { deleteDevMachineScopeSetting, getDevMachineScopeSetting, listDevMachineEnvironments, updateDevMachineScopeSetting } from '$lib/api/dev-machines';
	import type { GitHubRepo } from '$lib/types/github';
	import type { DevMachineEnvironment } from '$lib/types/dev-machine';
	import { appToast } from '$lib/features/toast/toast';
	import { createKeyboardHandler } from '$lib/utils/keyboard';
	import { m } from '$lib/paraglide/messages.js';
	import { getLocale, setLocale } from '$lib/paraglide/runtime.js';
	import {
		Trash2,
		MoreHorizontal,
		Circle,
		Play,
		CheckCircle2,
		XCircle,
		Calendar,
		List,
		BarChart3,
		ChevronRight,
		Box,
		Settings2,
		CircleUser,
		Layers,
		LayoutGrid
	} from 'lucide-svelte';
	import SidebarToggle from '$lib/components/layout/SidebarToggle.svelte';

	const slug = $derived(page.params.workspaceSlug ?? '');
	const projectId = $derived(page.params.projectId ?? '');

	let project = $state<Project | null>(null);
	let loading = $state(true);
	let statusOpen = $state(false);
	let actionsOpen = $state(false);
	let viewMode = $state<'list' | 'board' | 'gantt'>('list');
	let issueTab = $state<'assigned' | 'all'>('assigned');
	let filters = $state<ViewFilter>({});
	let filterProjects = $state<Project[]>([]);
	let labels = $state<LabelType[]>([]);
	let members = $state<WorkspaceMember[]>([]);
	let collapsedGroups = $state<Set<string>>(new Set());
	let lastSelectedId = $state<string | null>(null);
	let relationDialogOpen = $state(false);
	let relationIssue = $state<Issue | null>(null);
	let relationDefaultType = $state<RelationType>('related');
	let developmentOpen = $state(false);
	let developmentRepositories = $state<GitHubRepo[]>([]);
	let developmentEnvironments = $state<DevMachineEnvironment[]>([]);
	let developmentRepositoryId = $state('inherit');
	let developmentEnvironmentId = $state('inherit');
	let developmentLoading = $state(true);
	let developmentReady = $state(false);
	let savingDevelopment = $state(false);
	let canManageDevelopment = $state(false);
	let developmentRequestVersion = 0;
	let developmentSaveVersion = 0;

	const STATUS_OPTIONS: { value: ProjectStatus; label: string; icon: typeof Circle }[] = [
		{ value: 'planned', label: m['projects.status.planned'](), icon: Circle },
		{ value: 'in_progress', label: m['projects.status.in_progress'](), icon: Play },
		{ value: 'completed', label: m['projects.status.completed'](), icon: CheckCircle2 },
		{ value: 'cancelled', label: m['projects.status.cancelled'](), icon: XCircle }
	];

	function isCurrentDevelopmentScope(s: string, pid: string, version: number) {
		return slug === s && projectId === pid && developmentRequestVersion === version;
	}

	async function loadDevelopmentSettings(s: string, pid: string, version: number) {
		try {
			const workspace = await getWorkspace(s);
			if (!isCurrentDevelopmentScope(s, pid, version)) return;
			canManageDevelopment = hasPermission(workspace.current_user_role as Role, 'project:manage');
			const [github, developmentSetting, availableEnvironments] = await Promise.all([
				getGitHubStatus(s), getDevMachineScopeSetting(s, 'project', pid), listDevMachineEnvironments(s)
			]);
			if (!isCurrentDevelopmentScope(s, pid, version)) return;
			developmentRepositories = github.repos ?? [];
			developmentEnvironments = (availableEnvironments ?? []).filter((item) => item.status === 'ready');
			developmentRepositoryId = developmentSetting.github_repo_id ?? 'inherit';
			developmentEnvironmentId = developmentSetting.environment_id ?? 'inherit';
			developmentReady = true;
		} catch (error) {
			if (!isCurrentDevelopmentScope(s, pid, version)) return;
			appToast.apiError(error, m['projects.toast.failed_load_development']());
		} finally {
			if (isCurrentDevelopmentScope(s, pid, version)) developmentLoading = false;
		}
	}

	async function loadProject(s: string, pid: string) {
		loading = true;
		try {
			project = await getProject(s, pid);
			await loadIssues(s, pid);
			await statusesState.load(s);
			// Filter metadata (labels, members, projects for the FilterBuilder chips).
			void Promise.all([listProjects(s), listLabels(s), listMembers(s)]).then(([p, l, mem]) => {
				filterProjects = p;
				labels = l;
				members = mem;
			});
		} catch {
			appToast.error(m['projects.toast.not_found']());
			goto(`/${slug}/projects`);
		} finally {
			loading = false;
		}
	}

	async function loadIssues(s = slug, pid = projectId) {
		if (!authState.user || !pid) return;
		const params: Record<string, string> = {};

		// Tab-specific implicit filter: 'assigned' defaults to my issues.
		if (issueTab === 'assigned') {
			params.assignee = authState.user.id;
		}
		// 'all' applies no implicit filter: every issue in the project.

		// User filters from the FilterBuilder.
		for (const [key, value] of Object.entries(filters)) {
			if (value !== undefined && value !== '') {
				params[key] = value;
			}
		}

		// The project scope always wins over any filter value.
		params.project = pid;

		if (viewMode === 'gantt') {
			params.per_page = '200';
		} else {
			// Grouped rendering by status, like the Issues page.
			params.group_by = 'status';
			params.sort = 'priority';
			params.order = 'asc';
			// Kanban renders every card at once (same as my-issues board).
			if (viewMode === 'board') params.per_page = '200';
		}

		issuesState.groupBy = viewMode !== 'gantt' ? 'status' : null;
		await issuesState.load(s, params);
	}

	function handleIssueTabChange(tab: string) {
		issueTab = tab === 'all' ? 'all' : 'assigned';
		void loadIssues();
	}

	function handleFilterChange(f: ViewFilter) {
		filters = f;
		void loadIssues();
	}

	function toggleGroup(key: string) {
		const next = new Set(collapsedGroups);
		if (next.has(key)) {
			next.delete(key);
		} else {
			next.add(key);
		}
		collapsedGroups = next;
	}

	function handleAddRelation(issue: Issue, type: RelationType) {
		relationIssue = issue;
		relationDefaultType = type;
		relationDialogOpen = true;
	}

	$effect(() => {
		loadProject(slug, projectId);
	});

	$effect(() => {
		const s = slug;
		const pid = projectId;
		const version = ++developmentRequestVersion;
		developmentSaveVersion++;
		developmentOpen = false;
		developmentRepositories = [];
		developmentEnvironments = [];
		developmentRepositoryId = 'inherit';
		developmentEnvironmentId = 'inherit';
		developmentLoading = true;
		developmentReady = false;
		savingDevelopment = false;
		canManageDevelopment = false;
		if (!s || !pid) return;
		void loadDevelopmentSettings(s, pid, version);
		return () => {
			if (developmentRequestVersion === version) developmentRequestVersion++;
			developmentSaveVersion++;
		};
	});

	async function handleStatusChange(status: ProjectStatus) {
		if (!project) return;
		try {
			project = await updateProject(slug, project.id, { status });
			statusOpen = false;
			appToast.success(m['projects.toast.status_updated']());
		} catch (err: any) {
			appToast.apiError(err, m['projects.toast.failed_update_status']());
		}
	}

	async function handleDateChange(field: 'start_date' | 'target_date', value: string | null) {
		if (!project) return;
		try {
			project = await updateProject(slug, project.id, { [field]: value });
			appToast.success(m['projects.toast.date_updated']());
		} catch (err: any) {
			appToast.apiError(err, m['projects.toast.failed_update_date']());
		}
	}

	async function handleDelete() {
		if (!project) return;
		try {
			await deleteProject(slug, project.id);
			appToast.success(m['projects.toast.deleted']());
			goto(`/${slug}/projects`);
		} catch (err: any) {
			appToast.apiError(err, m['projects.toast.failed_delete']());
		}
	}

	async function saveDevelopmentSettings() {
		if (!canManageDevelopment || developmentLoading || !developmentReady || savingDevelopment) return;
		const s = slug;
		const pid = projectId;
		const requestVersion = developmentRequestVersion;
		const saveVersion = ++developmentSaveVersion;
		const repositoryId = developmentRepositoryId;
		const environmentId = developmentEnvironmentId;
		const repository = developmentRepositories.find((item) => item.id === repositoryId);
		savingDevelopment = true;
		try {
			if (repositoryId === 'inherit' && environmentId === 'inherit') {
				await deleteDevMachineScopeSetting(s, 'project', pid);
			} else {
				await updateDevMachineScopeSetting(s, {
					scope_type: 'project', scope_id: pid,
					github_repo_id: repository?.id, base_branch: repository?.default_branch,
					environment_id: environmentId === 'inherit' ? undefined : environmentId
				});
			}
			if (!isCurrentDevelopmentScope(s, pid, requestVersion) || developmentSaveVersion !== saveVersion) return;
			developmentOpen = false;
			appToast.success(m['projects.toast.development_saved']());
		} catch (error) {
			if (!isCurrentDevelopmentScope(s, pid, requestVersion) || developmentSaveVersion !== saveVersion) return;
			appToast.apiError(error, m['projects.toast.failed_save_development']());
		} finally {
			if (isCurrentDevelopmentScope(s, pid, requestVersion) && developmentSaveVersion === saveVersion) savingDevelopment = false;
		}
	}

	const keyHandler = createKeyboardHandler([
		{ key: 'a', ctrl: true, handler: () => issuesState.selectAll() },
		{ key: 'Escape', handler: () => issuesState.clearSelection() },
	]);

	onMount(() => {
		document.addEventListener('keydown', keyHandler);
		return () => document.removeEventListener('keydown', keyHandler);
	});

	function statusVariant(status: ProjectStatus): 'default' | 'secondary' | 'outline' | 'destructive' {
		switch (status) {
			case 'in_progress': return 'default';
			case 'completed': return 'secondary';
			case 'cancelled': return 'destructive';
			default: return 'outline';
		}
	}
</script>

<div class="flex h-full flex-col">
	{#if !loading && project}
		<!-- Header -->
		<div class="flex h-[49px] items-center justify-between border-b border-[var(--app-border)] px-6">
			<div class="flex items-center gap-3">
				<SidebarToggle />
				<nav class="flex items-center gap-1.5 text-sm">
					<a href="/{slug}/projects" class="flex items-center gap-1.5 text-[var(--color-text-tertiary)] hover:text-[var(--color-text-secondary)]">
						<Box size={14} class="shrink-0" />
						{m['projects.title']()}
					</a>
					<ChevronRight size={12} class="shrink-0 text-[var(--color-text-tertiary)]" />
					<span class="font-medium text-[var(--color-text-primary)]">{project.name}</span>
				</nav>
				<Popover.Root bind:open={statusOpen}>
					<Popover.Trigger>
						<Badge variant={statusVariant(project.status)} class="cursor-pointer text-[10px]">
							{m[`projects.status.${project.status}`]()}
						</Badge>
					</Popover.Trigger>
					<Popover.Content class="w-40 p-1" align="start">
						{#each STATUS_OPTIONS as option}
							{@const StatusIcon = option.icon}
						<button
								onclick={() => handleStatusChange(option.value)}
								class="flex w-full items-center gap-2 rounded-md px-2 py-1.5 text-sm text-[var(--color-text-primary)] hover:bg-[var(--color-bg-hover)] {project.status === option.value ? 'bg-[var(--color-bg-hover)]' : ''}"
							>
								<StatusIcon size={14} />
								{option.label}
							</button>
						{/each}
					</Popover.Content>
				</Popover.Root>
			</div>
			<div class="flex items-center gap-2">
				<Button variant="ghost" size="icon-sm" disabled={developmentLoading || !developmentReady} onclick={() => (developmentOpen = true)} title={developmentLoading ? m['projects.development.loading']() : developmentReady ? canManageDevelopment ? m['projects.development.settings']() : m['projects.development.view_settings']() : m['projects.development.unavailable']()}><Settings2 size={15} /></Button>
				<!-- View switcher -->
				<div class="flex rounded-md border border-[var(--app-border)]">
					<button
						onclick={() => { if (viewMode !== 'list') { viewMode = 'list'; void loadIssues(); } }}
						class="rounded-l-md px-2 py-1 {viewMode === 'list' ? 'bg-[var(--color-bg-hover)] text-[var(--color-text-primary)]' : 'text-[var(--color-text-tertiary)] hover:bg-[var(--color-bg-hover)]'}"
						title={m['projects.list_view']()}
					>
						<List size={14} />
					</button>
					<button
						onclick={() => { if (viewMode !== 'board') { viewMode = 'board'; void loadIssues(); } }}
						class="border-l border-[var(--app-border)] px-2 py-1 {viewMode === 'board' ? 'bg-[var(--color-bg-hover)] text-[var(--color-text-primary)]' : 'text-[var(--color-text-tertiary)] hover:bg-[var(--color-bg-hover)]'}"
						title={m['projects.board_view']()}
					>
						<LayoutGrid size={14} />
					</button>
					<button
						onclick={() => { if (viewMode !== 'gantt') { viewMode = 'gantt'; void loadIssues(); } }}
						class="rounded-r-md px-2 py-1 {viewMode === 'gantt' ? 'bg-[var(--color-bg-hover)] text-[var(--color-text-primary)]' : 'text-[var(--color-text-tertiary)] hover:bg-[var(--color-bg-hover)]'}"
						title={m['projects.gantt_view']()}
					>
						<BarChart3 size={14} />
					</button>
				</div>

				<Popover.Root bind:open={actionsOpen}>
					<Popover.Trigger>
						<Button variant="ghost" size="icon-sm">
							<MoreHorizontal size={14} />
						</Button>
					</Popover.Trigger>
					<Popover.Content class="w-40 p-1" align="end">
						<button
							onclick={() => { actionsOpen = false; handleDelete(); }}
							class="flex w-full items-center gap-2 rounded-md px-2 py-1.5 text-sm text-[var(--color-error)] hover:bg-[var(--color-bg-hover)]"
						>
								<Trash2 size={14} />
								{m['projects.delete']()}
						</button>
					</Popover.Content>
				</Popover.Root>
			</div>
		</div>

		<!-- Project info -->
		<div class="border-b border-[var(--app-border)] px-6 py-4">
			<div class="flex items-center gap-4 text-xs text-[var(--color-text-tertiary)]">
				<div class="flex items-center gap-1.5">
					<Calendar size={12} />
					<span>{m['projects.start_date']()}</span>
					<DatePickerPopover
						value={project.start_date}
						onchange={(d) => handleDateChange('start_date', d)}
							placeholder={m['projects.set_start']()}
					/>
				</div>
				<div class="flex items-center gap-1.5">
					<span>{m['projects.target_date']()}</span>
					<DatePickerPopover
						value={project.target_date}
						onchange={(d) => handleDateChange('target_date', d)}
						placeholder={m['projects.set_target']()}
					/>
				</div>
				{#if project.progress}
					<span>{m['projects.progress']({ completed: project.progress.completed, total: project.progress.total })}</span>
				{/if}
			</div>
			{#if project.description}
				<p class="mt-2 text-sm text-[var(--color-text-secondary)]">{project.description}</p>
			{/if}
			{#if project.progress && project.progress.total > 0}
				<div class="mt-3 w-64">
					<div class="flex items-center gap-3">
						<div class="relative h-1.5 flex-1 overflow-hidden rounded-full bg-[var(--color-bg-tertiary)]">
							<div
								class="absolute left-0 top-0 h-full rounded-full bg-[var(--color-success)]"
								style="width: {project.progress.total > 0 ? ((project.progress.completed + project.progress.cancelled) / project.progress.total) * 100 : 0}%"
							></div>
						</div>
						<span class="shrink-0 text-xs tabular-nums text-[var(--color-text-tertiary)]">
							{project.progress.total > 0 ? Math.round(((project.progress.completed + project.progress.cancelled) / project.progress.total) * 100) : 0}%
						</span>
					</div>
				</div>
			{/if}
		</div>

		<!-- Issue tabs: assigned (default) / all -->
		<Tabs.Root value={issueTab} onValueChange={handleIssueTabChange}>
			<Tabs.List class="w-full justify-start gap-1.5 rounded-none border-none bg-transparent px-6 pt-4 pb-2">
				<Tabs.Trigger
					value="assigned"
					class="flex-none h-auto rounded-full border border-[var(--app-border)] px-2.5 py-1 text-xs text-[var(--color-text-tertiary)] shadow-none data-[state=active]:border-[var(--app-accent)]/30 data-[state=active]:bg-[var(--app-accent)]/10 data-[state=active]:text-[var(--app-accent-light)] data-[state=active]:shadow-none"
				>
					<CircleUser size={13} class="mr-1" />
					{m['my_issues.tab.assigned']()}
				</Tabs.Trigger>
				<Tabs.Trigger
					value="all"
					class="flex-none h-auto rounded-full border border-[var(--app-border)] px-2.5 py-1 text-xs text-[var(--color-text-tertiary)] shadow-none data-[state=active]:border-[var(--app-accent)]/30 data-[state=active]:bg-[var(--app-accent)]/10 data-[state=active]:text-[var(--app-accent-light)] data-[state=active]:shadow-none"
				>
					<Layers size={13} class="mr-1" />
					{m['my_issues.tab.all']()}
				</Tabs.Trigger>
			</Tabs.List>
		</Tabs.Root>

		<!-- Filter bar -->
		<FilterBuilder
			bind:filters
			projects={filterProjects}
			{labels}
			{members}
			onchange={handleFilterChange}
		/>

		<!-- Content -->
		{#if viewMode === 'list'}
			<div class="flex-1 overflow-y-auto">
				{#if !issuesState.loading && issuesState.issues.length === 0}
					<EmptyState
						title={issueTab === 'assigned' ? m['my_issues.empty.assigned.title']() : m['projects.no_issues']()}
						description={issueTab === 'assigned'
							? m['my_issues.empty.assigned.description']()
							: m['projects.no_issues_desc']()}
					/>
				{:else if issuesState.groupBy}
					{#each issuesState.groupedIssues as group (group.key)}
						<section>
							<IssueGroupHeader
								groupKey={group.key}
								groupBy={issuesState.groupBy}
								groupLabel={group.label}
								count={group.issues.length}
								collapsed={collapsedGroups.has(group.key)}
								ontoggle={() => toggleGroup(group.key)}
							/>
							{#if !collapsedGroups.has(group.key)}
								{#each group.issues as issue (issue.id)}
									<IssueRow
										{issue}
										{slug}
										{members}
										{labels}
										projects={filterProjects}
										onclick={(i) => { lastSelectedId = i.id; goto(`/${slug}/issue/${i.identifier}`); }}
										{lastSelectedId}
										onlastselected={(id) => lastSelectedId = id}
										onaddrelation={handleAddRelation}
									/>
								{/each}
							{/if}
						</section>
					{/each}
				{:else}
					{#each issuesState.issues as issue (issue.id)}
						<IssueRow
							{issue}
							{slug}
							{members}
							{labels}
							projects={filterProjects}
							onclick={(i) => { lastSelectedId = i.id; goto(`/${slug}/issue/${i.identifier}`); }}
							{lastSelectedId}
							onlastselected={(id) => lastSelectedId = id}
							onaddrelation={handleAddRelation}
						/>
					{/each}
				{/if}
				<IssueListLoadMore />
				<BulkActionBar
					{slug}
					{labels}
					{members}
					onlabelcreated={(label) => (labels = [label, ...labels.filter((existing) => existing.id !== label.id)])}
				/>
			</div>
		{:else if viewMode === 'board'}
			{#if issuesState.issues.length === 0 && !issuesState.loading}
				<div class="flex-1 overflow-y-auto">
					<EmptyState
						title={issueTab === 'assigned' ? m['my_issues.empty.assigned.title']() : m['projects.no_issues']()}
						description={issueTab === 'assigned'
							? m['my_issues.empty.assigned.description']()
							: m['projects.no_issues_desc']()}
					/>
				</div>
			{:else if !issuesState.loading}
				<div class="flex-1 overflow-hidden">
					<KanbanBoard
						issuesByStatus={issuesState.issuesByStatus}
						{slug}
						{members}
						{labels}
						onissueclick={(i) => { lastSelectedId = i.id; goto(`/${slug}/issue/${i.identifier}`); }}
					/>
				</div>
			{/if}
		{:else}
			<div class="flex-1 min-h-0 px-4 py-3">
				{#if !issuesState.loading}
					<GanttChart
						issues={issuesState.issues}
						onissueclick={(i) => goto(`/${slug}/issue/${i.identifier}`)}
					/>
				{/if}
			</div>
		{/if}
	{/if}
</div>

<Dialog.Root bind:open={developmentOpen}>
	<Dialog.Content class="sm:max-w-md">
		<Dialog.Header><Dialog.Title>{m['projects.development.title']()}</Dialog.Title><Dialog.Description>{m['projects.development.description']()}</Dialog.Description></Dialog.Header>
		{#if !canManageDevelopment}<p class="rounded-md border border-[var(--app-border)] p-3 text-xs text-[var(--color-text-tertiary)]">{m['projects.development.permission_note']()}</p>{/if}
		<div class="space-y-4">
			<div class="space-y-1"><Label>{m['projects.development.repository']()}</Label><Select.Root type="single" value={developmentRepositoryId} disabled={developmentLoading || !developmentReady || !canManageDevelopment} onValueChange={(value) => value && (developmentRepositoryId = value)}><Select.Trigger class="w-full">{developmentLoading ? m['common.loading']() : developmentRepositories.find((item) => item.id === developmentRepositoryId)?.full_name ?? m['projects.development.team_or_workspace_default']()}</Select.Trigger><Select.Content><Select.Item value="inherit" label={m['projects.development.inherited_default']()}>{m['projects.development.inherited_default']()}</Select.Item>{#each developmentRepositories as repository}<Select.Item value={repository.id} label={repository.full_name}>{repository.full_name}</Select.Item>{/each}</Select.Content></Select.Root></div>
			<div class="space-y-1"><Label>{m['projects.development.environment']()}</Label><Select.Root type="single" value={developmentEnvironmentId} disabled={developmentLoading || !developmentReady || !canManageDevelopment} onValueChange={(value) => value && (developmentEnvironmentId = value)}><Select.Trigger class="w-full">{developmentLoading ? m['common.loading']() : developmentEnvironments.find((item) => item.id === developmentEnvironmentId)?.name ?? m['projects.development.team_or_workspace_default']()}</Select.Trigger><Select.Content><Select.Item value="inherit" label={m['projects.development.inherited_default']()}>{m['projects.development.inherited_default']()}</Select.Item>{#each developmentEnvironments as environment}<Select.Item value={environment.id} label={environment.name}>{environment.name}</Select.Item>{/each}</Select.Content></Select.Root></div>
		</div>
		<Dialog.Footer><Button variant="outline" onclick={() => (developmentOpen = false)}>{m['common.cancel']()}</Button><Button onclick={saveDevelopmentSettings} disabled={developmentLoading || !developmentReady || savingDevelopment || !canManageDevelopment}>{savingDevelopment ? m['common.saving']() : m['common.save']()}</Button></Dialog.Footer>
	</Dialog.Content>
</Dialog.Root>

<AddRelationDialog
	bind:open={relationDialogOpen}
	{slug}
	identifier={relationIssue?.identifier ?? ''}
	defaultType={relationDefaultType}
	oncreated={() => void loadIssues()}
/>
